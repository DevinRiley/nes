package relay

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"net/url"
	"strconv"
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
	// InputDelay is the netplay input delay the host chose, once the game
	// has started
	InputDelay int

	conn      *websocket.Conn
	borrowing bool // this player is borrowing the host's ROM
	ctx       context.Context
	cancel    context.CancelFunc
	incoming  chan []byte
	outgoing  chan []byte

	mu  sync.Mutex
	err error
}

// Options are what a player connects to a relay with.
type Options struct {
	// Room is the code of the room to join, or empty to create one
	Room string

	// Game identifies the game, from a checksum of the ROM. A player
	// joining with 0 borrows the host's ROM.
	Game uint32

	// InputDelay is the netplay input delay for both players, up to 8
	// frames, which the host chooses
	InputDelay int

	// Console is which console the game's for, "nes" if it's empty, so
	// players can't join a room for another
	Console string
}

// Connect connects to the relay server at serverURL, a ws:// or wss://
// URL, and creates or joins a room. It returns once the server has put the
// player in the room.
func Connect(ctx context.Context, serverURL string, options Options) (*Conn, error) {
	u, err := url.Parse(serverURL)
	if err != nil {
		return nil, err
	}
	query := u.Query()
	if options.Game != 0 {
		query.Set("game", fmt.Sprintf("%08x", options.Game))
	}
	if options.Console != "" {
		query.Set("console", options.Console)
	}
	if options.Room != "" {
		query.Set("room", options.Room)
	} else {
		query.Set("delay", strconv.Itoa(options.InputDelay))
	}
	u.RawQuery = query.Encode()

	conn, _, err := websocket.Dial(ctx, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("connecting to the netplay server: %w", err)
	}
	conn.SetReadLimit(romChunkSize + romChunkHeader)

	m, err := receiveMessage(ctx, conn)
	if err != nil {
		conn.CloseNow()
		return nil, err
	}

	connCtx, cancel := context.WithCancel(context.Background())
	return &Conn{
		Room:      m.Room,
		Player:    m.Player,
		conn:      conn,
		borrowing: options.Game == 0,
		ctx:       connCtx,
		cancel:    cancel,
		incoming:  make(chan []byte, 256),
		outgoing:  make(chan []byte, 64),
	}, nil
}

// WaitForStart waits for the other player to join, then starts passing
// packets. The host passes their ROM, the contents of the .nes file, to
// lend it if the other player joined without one; the player borrowing it
// gets it back.
func (c *Conn) WaitForStart(ctx context.Context, rom []byte) ([]byte, error) {
	m, err := receiveMessage(ctx, c.conn)
	if err != nil {
		return nil, err
	}
	c.InputDelay = m.InputDelay
	if m.Lend {
		if err := c.lendROM(ctx, rom); err != nil {
			return nil, err
		}
	}
	if c.borrowing {
		if rom, err = c.borrowROM(ctx); err != nil {
			return nil, err
		}
	}

	go c.readPackets()
	go c.writePackets()
	return rom, nil
}

// lendROM sends the ROM to the other player in chunks.
func (c *Conn) lendROM(ctx context.Context, rom []byte) error {
	if len(rom) == 0 {
		return errors.New("the other player needs to borrow a ROM, but there isn't one to lend")
	}
	checksum := crc32.ChecksumIEEE(rom)
	for offset := 0; offset < len(rom); offset += romChunkSize {
		end := offset + romChunkSize
		if end > len(rom) {
			end = len(rom)
		}
		chunk := make([]byte, romChunkHeader, romChunkHeader+end-offset)
		chunk[0] = 'R'
		binary.LittleEndian.PutUint32(chunk[1:], uint32(len(rom)))
		binary.LittleEndian.PutUint32(chunk[5:], uint32(offset))
		binary.LittleEndian.PutUint32(chunk[9:], checksum)
		chunk = append(chunk, rom[offset:end]...)
		if err := c.conn.Write(ctx, websocket.MessageBinary, chunk); err != nil {
			return closeError(err)
		}
	}
	return nil
}

// borrowROM receives the host's ROM, and checks it arrived intact.
func (c *Conn) borrowROM(ctx context.Context) ([]byte, error) {
	var rom []byte
	var checksum uint32
	received := 0
	for rom == nil || received < len(rom) {
		kind, chunk, err := c.conn.Read(ctx)
		if err != nil {
			return nil, closeError(err)
		}
		if kind != websocket.MessageBinary || len(chunk) < romChunkHeader || chunk[0] != 'R' {
			return nil, errors.New("expected the host's ROM")
		}
		size := int(binary.LittleEndian.Uint32(chunk[1:]))
		offset := int(binary.LittleEndian.Uint32(chunk[5:]))
		data := chunk[romChunkHeader:]
		if rom == nil {
			if size == 0 || size > maxROMSize {
				return nil, fmt.Errorf("the host's ROM is too big: %d bytes", size)
			}
			rom = make([]byte, size)
			checksum = binary.LittleEndian.Uint32(chunk[9:])
		}
		if size != len(rom) || offset+len(data) > len(rom) {
			return nil, errors.New("the host's ROM arrived garbled")
		}
		received += copy(rom[offset:], data)
	}
	if crc32.ChecksumIEEE(rom) != checksum {
		return nil, errors.New("the host's ROM arrived garbled")
	}
	return rom, nil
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
