package relay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sync"

	"github.com/coder/websocket"
)

// Conn is a player's connection to the other player through a relay
// server. Once the game has started, it's a netplay.Transport.
type Conn struct {
	// Room is the room's code, to give the other player
	Room string
	// Player is 0 for player 1, the player who created the room, or 1
	Player int

	conn     *websocket.Conn
	ctx      context.Context
	cancel   context.CancelFunc
	incoming chan []byte
	outgoing chan []byte

	mu  sync.Mutex
	err error
}

// Connect connects to the relay server at serverURL, a ws:// or wss://
// URL, for a game identified by a checksum. With an empty room, it creates
// a room for the other player to join; otherwise it joins that room. It
// returns once the server has put the player in the room.
func Connect(ctx context.Context, serverURL, room string, game uint32) (*Conn, error) {
	u, err := url.Parse(serverURL)
	if err != nil {
		return nil, err
	}
	query := u.Query()
	query.Set("game", fmt.Sprintf("%08x", game))
	if room != "" {
		query.Set("room", room)
	}
	u.RawQuery = query.Encode()

	conn, _, err := websocket.Dial(ctx, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("connecting to the netplay server: %w", err)
	}

	m, err := receiveMessage(ctx, conn)
	if err != nil {
		conn.CloseNow()
		return nil, err
	}

	connCtx, cancel := context.WithCancel(context.Background())
	return &Conn{
		Room:     m.Room,
		Player:   m.Player,
		conn:     conn,
		ctx:      connCtx,
		cancel:   cancel,
		incoming: make(chan []byte, 256),
		outgoing: make(chan []byte, 64),
	}, nil
}

// WaitForStart waits for the other player to join, then starts passing
// packets.
func (c *Conn) WaitForStart(ctx context.Context) error {
	if _, err := receiveMessage(ctx, c.conn); err != nil {
		return err
	}
	go c.readPackets()
	go c.writePackets()
	return nil
}

// receiveMessage reads the server's next message, and returns its error,
// if it's one.
func receiveMessage(ctx context.Context, conn *websocket.Conn) (message, error) {
	var m message
	kind, data, err := conn.Read(ctx)
	if err != nil {
		return m, closeError(err)
	}
	if kind != websocket.MessageText || json.Unmarshal(data, &m) != nil {
		return m, errors.New("unexpected message from the netplay server")
	}
	if m.Error != "" {
		return m, errors.New(m.Error)
	}
	return m, nil
}

// Send sends a packet to the other player. It doesn't wait: if packets
// are piling up, it drops it, which netplay copes with.
func (c *Conn) Send(packet []byte) error {
	if err := c.Err(); err != nil {
		return err
	}
	select {
	case c.outgoing <- append([]byte{}, packet...):
	default:
	}
	return nil
}

// Receive returns the next packet from the other player, or nil if there
// isn't one.
func (c *Conn) Receive() ([]byte, error) {
	select {
	case packet := <-c.incoming:
		return packet, nil
	default:
		return nil, c.Err()
	}
}

// Err returns why the connection ended, if it has.
func (c *Conn) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

func (c *Conn) fail(err error) {
	c.mu.Lock()
	if c.err == nil {
		c.err = closeError(err)
	}
	c.mu.Unlock()
	c.cancel()
}

// Close leaves the game.
func (c *Conn) Close() error {
	c.cancel()
	return c.conn.Close(websocket.StatusNormalClosure, "")
}

func (c *Conn) readPackets() {
	for {
		kind, data, err := c.conn.Read(c.ctx)
		if err != nil {
			c.fail(err)
			return
		}
		if kind != websocket.MessageBinary {
			continue
		}
		select {
		case c.incoming <- data:
		default:
			// the game isn't keeping up; netplay copes with lost packets
		}
	}
}

func (c *Conn) writePackets() {
	for {
		select {
		case <-c.ctx.Done():
			return
		case packet := <-c.outgoing:
			if err := c.conn.Write(c.ctx, websocket.MessageBinary, packet); err != nil {
				c.fail(err)
				return
			}
		}
	}
}

// closeError turns the connection closing into an error that says why.
func closeError(err error) error {
	var closed websocket.CloseError
	if errors.As(err, &closed) && closed.Reason != "" {
		return errors.New(closed.Reason)
	}
	return err
}
