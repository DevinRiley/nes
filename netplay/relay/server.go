//go:build !js

package relay

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"math/big"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// Handler is the relay server. It handles WebSocket connections from
// players, with the room code, if they're joining a room, a checksum of
// their game, which console it's for, and for the host, the input delay to
// use, as the room, game, console, and delay query parameters. A player
// joining without a game borrows the host's. The server doesn't look at
// the games' packets, so it works for any console, and rooms only keep
// which one, so players can't join a room for another.
type Handler struct {
	mu      sync.Mutex
	rooms   map[string]*room
	limits  Limits
	clients map[string]int // each client's connections, when they're limited
}

type room struct {
	console    string
	game       string
	inputDelay int
	lend       bool // the player joining is borrowing the host's ROM
	players    [2]*websocket.Conn
	started    chan struct{}
	done       chan struct{} // closed when a player leaves
	once       sync.Once
}

// the most a player waits in a room for the other one
const waitTimeout = 30 * time.Minute

func NewHandler() *Handler {
	return &Handler{rooms: map[string]*room{}, clients: map[string]int{}}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	// game packets are tiny, but a lent ROM is sent in chunks this big
	conn.SetReadLimit(romChunkSize + romChunkHeader)
	ctx := r.Context()

	if h.limits.MaxPerClient > 0 {
		client := h.limits.ClientAddress(r)
		if !h.connect(client) {
			refuse(ctx, conn, "too many connections from your address")
			return
		}
		defer h.disconnect(client)
	}

	query := r.URL.Query()
	code, game, console := query.Get("room"), query.Get("game"), query.Get("console")
	if console == "" {
		console = defaultConsole
	}
	inputDelay, err := strconv.Atoi(query.Get("delay"))
	if err != nil || inputDelay < 0 || inputDelay > maxInputDelay {
		inputDelay = 2
	}
	rm, player, errMessage := h.join(code, console, game, inputDelay, conn)
	if errMessage != "" {
		refuse(ctx, conn, errMessage)
		return
	}
	defer h.leave(code, rm, player)
	if code == "" {
		code = h.codeOf(rm)
	}

	if err := send(ctx, conn, message{Room: code, Player: player}); err != nil {
		return
	}
	if player == 1 {
		close(rm.started)
	}

	// read the player's messages from the start, to find out if they
	// leave while waiting, and once the game starts, to forward them
	left := make(chan struct{})
	go func() {
		defer close(left)
		forward(ctx, conn, rm, player)
	}()

	// wait for the other player
	select {
	case <-rm.started:
	case <-rm.done:
		return
	case <-left:
		return
	case <-ctx.Done():
		return
	case <-time.After(waitTimeout):
		send(ctx, conn, message{Error: "nobody joined the room"})
		return
	}
	start := message{Room: code, Player: player, Start: true, Lend: player == 0 && rm.lend, InputDelay: rm.inputDelay}
	if err := send(ctx, conn, start); err != nil {
		return
	}
	<-left
	rm.players[1-player].Close(websocket.StatusNormalClosure, "the other player left")
}

// forward reads a player's messages until they leave, and once the game's
// started, forwards their packets, and a lent ROM, to the other player.
// Players send nothing before the game starts.
func forward(ctx context.Context, conn *websocket.Conn, rm *room, player int) {
	for {
		kind, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		select {
		case <-rm.started:
		default:
			continue
		}
		if kind == websocket.MessageBinary {
			// a slow connection mustn't hold up this one
			writeCtx, cancel := context.WithTimeout(ctx, time.Second)
			rm.players[1-player].Write(writeCtx, websocket.MessageBinary, data)
			cancel()
		}
	}
}

// join puts a player in a room: a new one if code is empty, or the one
// with that code. It returns the room and which player they are, or why
// they can't join.
func (h *Handler) join(code, console, game string, inputDelay int, conn *websocket.Conn) (*room, int, string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if code == "" {
		if game == "" {
			return nil, 0, "to host a game, you need to choose a ROM"
		}
		if h.limits.MaxRooms > 0 && len(h.rooms) >= h.limits.MaxRooms {
			return nil, 0, "the server has too many games going: try again later"
		}
		rm := &room{console: console, game: game, inputDelay: inputDelay, started: make(chan struct{}), done: make(chan struct{})}
		rm.players[0] = conn
		h.rooms[h.newCode()] = rm
		return rm, 0, ""
	}

	rm, ok := h.rooms[code]
	switch {
	case !ok:
		return nil, 0, "there's no room " + code
	case rm.console != console:
		return nil, 0, "room " + code + " is playing a game for another console"
	case rm.players[1] != nil:
		return nil, 0, "the room is full"
	case game != "" && rm.game != game:
		return nil, 0, "the other player is playing a different game"
	}
	rm.players[1] = conn
	rm.lend = game == ""
	return rm, 1, ""
}

// leave ends the game in a room when a player leaves.
func (h *Handler) leave(code string, rm *room, player int) {
	rm.once.Do(func() { close(rm.done) })

	h.mu.Lock()
	defer h.mu.Unlock()
	for code, r := range h.rooms {
		if r == rm {
			delete(h.rooms, code)
		}
	}
}

func (h *Handler) codeOf(rm *room) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	for code, r := range h.rooms {
		if r == rm {
			return code
		}
	}
	return ""
}

// Room codes are 4 letters, leaving out ones that are easy to mix up.
const codeLetters = "ABCDEFGHJKLMNPQRSTUVWXYZ"

func (h *Handler) newCode() string {
	for {
		code := make([]byte, 4)
		for i := range code {
			n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(codeLetters))))
			code[i] = codeLetters[n.Int64()]
		}
		if _, taken := h.rooms[string(code)]; !taken {
			return string(code)
		}
	}
}

// refuse tells a player why they can't play, and disconnects them.
func refuse(ctx context.Context, conn *websocket.Conn, why string) {
	send(ctx, conn, message{Error: why})
	conn.Close(websocket.StatusPolicyViolation, why)
}

func send(ctx context.Context, conn *websocket.Conn, m message) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return conn.Write(ctx, websocket.MessageText, data)
}
