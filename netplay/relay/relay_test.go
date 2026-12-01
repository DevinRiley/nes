//go:build !js

package relay

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DevinRiley/nes/netplay"
)

func newServer(t *testing.T) string {
	server := httptest.NewServer(NewHandler())
	t.Cleanup(server.Close)
	return "ws" + strings.TrimPrefix(server.URL, "http")
}

func testContext(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// connectBoth creates a room and joins it, and waits for the game to start.
func connectBoth(t *testing.T, url string) (*Conn, *Conn) {
	ctx := testContext(t)
	host, err := Connect(ctx, url, Options{Game: 1234, InputDelay: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(host.Room) != 4 || host.Player != 0 {
		t.Fatalf("expected a 4 letter room and player 0, got %q and %d", host.Room, host.Player)
	}
	guest, err := Connect(ctx, url, Options{Room: host.Room, Game: 1234})
	if err != nil {
		t.Fatal(err)
	}
	if guest.Room != host.Room || guest.Player != 1 {
		t.Fatalf("expected to join room %s as player 1, got %s and %d", host.Room, guest.Room, guest.Player)
	}

	started := make(chan error, 2)
	for _, c := range []*Conn{host, guest} {
		c := c
		go func() {
			_, err := c.WaitForStart(ctx, nil)
			started <- err
		}()
	}
	for i := 0; i < 2; i++ {
		if err := <-started; err != nil {
			t.Fatal(err)
		}
	}
	if host.InputDelay != 3 || guest.InputDelay != 3 {
		t.Errorf("both players should use the host's input delay, got %d and %d", host.InputDelay, guest.InputDelay)
	}
	return host, guest
}

// receive waits for a packet.
func receive(t *testing.T, c *Conn) []byte {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		packet, err := c.Receive()
		if err != nil {
			t.Fatal(err)
		}
		if packet != nil {
			return packet
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("no packet arrived")
	return nil
}

func TestPlayersExchangePackets(t *testing.T) {
	host, guest := connectBoth(t, newServer(t))
	defer host.Close()
	defer guest.Close()

	host.Send([]byte("hello"))
	if packet := receive(t, guest); string(packet) != "hello" {
		t.Errorf("expected hello, got %q", packet)
	}
	guest.Send([]byte("hi"))
	if packet := receive(t, host); string(packet) != "hi" {
		t.Errorf("expected hi, got %q", packet)
	}
}

func TestBorrowingTheHostsROM(t *testing.T) {
	url := newServer(t)
	ctx := testContext(t)

	// a ROM bigger than a chunk
	rom := make([]byte, 3*romChunkSize+123)
	for i := range rom {
		rom[i] = byte(i * 7)
	}

	host, err := Connect(ctx, url, Options{Game: 1234, InputDelay: 3})
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	guest, err := Connect(ctx, url, Options{Room: host.Room, Game: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer guest.Close()

	hostErr := make(chan error, 1)
	go func() {
		_, err := host.WaitForStart(ctx, rom)
		hostErr <- err
	}()
	borrowed, err := guest.WaitForStart(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := <-hostErr; err != nil {
		t.Fatal(err)
	}
	if string(borrowed) != string(rom) {
		t.Fatal("the guest should get a copy of the host's ROM")
	}

	// then packets flow as usual
	host.Send([]byte("hello"))
	if packet := receive(t, guest); string(packet) != "hello" {
		t.Errorf("expected hello, got %q", packet)
	}
}

func TestJoiningErrors(t *testing.T) {
	url := newServer(t)
	ctx := testContext(t)

	if _, err := Connect(ctx, url, Options{Room: "ZZZZ", Game: 1234}); err == nil || !strings.Contains(err.Error(), "no room") {
		t.Error("joining a room that doesn't exist should fail, got", err)
	}
	if _, err := Connect(ctx, url, Options{Game: 0, InputDelay: 3}); err == nil || !strings.Contains(err.Error(), "choose a ROM") {
		t.Error("hosting without a game should fail, got", err)
	}

	host, err := Connect(ctx, url, Options{Game: 1234, InputDelay: 3})
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	if _, err := Connect(ctx, url, Options{Room: host.Room, Game: 5678}); err == nil || !strings.Contains(err.Error(), "different game") {
		t.Error("joining with a different game should fail, got", err)
	}

	if _, err := Connect(ctx, url, Options{Room: host.Room, Game: 1234, Console: "snes"}); err == nil || !strings.Contains(err.Error(), "another console") {
		t.Error("joining a room for another console should fail, got", err)
	}

	guest, err := Connect(ctx, url, Options{Room: host.Room, Game: 1234})
	if err != nil {
		t.Fatal(err)
	}
	defer guest.Close()
	if _, err := Connect(ctx, url, Options{Room: host.Room, Game: 1234}); err == nil || !strings.Contains(err.Error(), "full") {
		t.Error("joining a full room should fail, got", err)
	}
}

func TestOtherPlayerLeaving(t *testing.T) {
	host, guest := connectBoth(t, newServer(t))
	defer host.Close()
	guest.Close()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := host.Receive(); err != nil {
			if !strings.Contains(err.Error(), "left") {
				t.Error("expected to hear the other player left, got", err)
			}
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Error("the host should find out the other player left")
}

// counter is a deterministic game: its state is a hash of the inputs.
type counter struct {
	state uint32
	slots [netplay.StateSlots]uint32
}

func (c *counter) RunFrame(inputs [2]byte, headless bool) {
	c.state = (c.state^uint32(inputs[0])<<8^uint32(inputs[1]))*16777619 + 1
}
func (c *counter) SaveState(slot int)       { c.slots[slot] = c.state }
func (c *counter) LoadState(slot int)       { c.state = c.slots[slot] }
func (c *counter) Checksum(slot int) uint32 { return c.slots[slot] }

func TestNetplayOverTheRelay(t *testing.T) {
	host, guest := connectBoth(t, newServer(t))
	defer host.Close()
	defer guest.Close()

	var games [2]*counter
	var sessions [2]*netplay.Session
	for i, conn := range []*Conn{host, guest} {
		games[i] = &counter{}
		sessions[i] = netplay.NewSession(games[i], conn, netplay.Options{Player: conn.Player, InputDelay: 2})
	}

	// play at about 60 frames a second for 2 seconds, then let the inputs
	// settle
	for frame := 0; frame < 150; frame++ {
		for i, session := range sessions {
			input := byte(frame / 10 * (i + 1))
			if frame >= 120 {
				input = 0
			}
			if _, err := session.Update(input); err != nil {
				t.Fatal(err)
			}
		}
		time.Sleep(16 * time.Millisecond)
	}

	a, b := sessions[0].Stats(), sessions[1].Stats()
	if a.Frame < 100 || b.Frame < 100 {
		t.Fatalf("the players only got to frames %d and %d", a.Frame, b.Frame)
	}
	if a.Frame == b.Frame && games[0].state != games[1].state {
		t.Error("the players' games should match")
	}
}

func TestHostLeavingBeforeAnyoneJoins(t *testing.T) {
	url := newServer(t)
	ctx := testContext(t)
	host, err := Connect(ctx, url, Options{Game: 1234, InputDelay: 3})
	if err != nil {
		t.Fatal(err)
	}
	host.Close()

	// the room goes away, rather than waiting for a guest
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, err := Connect(ctx, url, Options{Room: host.Room, Game: 1234})
		if err != nil && strings.Contains(err.Error(), "no room") {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("the room should go away when its host leaves")
}

func TestLimits(t *testing.T) {
	server := httptest.NewServer(NewLimitedHandler(Limits{MaxRooms: 2, MaxPerClient: 3}))
	t.Cleanup(server.Close)
	url := "ws" + strings.TrimPrefix(server.URL, "http")
	ctx := testContext(t)

	var conns []*Conn
	for i := 0; i < 2; i++ {
		c, err := Connect(ctx, url, Options{Game: 1234})
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, c)
	}
	if _, err := Connect(ctx, url, Options{Game: 1234}); err == nil || !strings.Contains(err.Error(), "too many games") {
		t.Errorf("expected there to be too many rooms, got %v", err)
	}
	guest, err := Connect(ctx, url, Options{Room: conns[0].Room, Game: 1234})
	if err != nil {
		t.Fatalf("joining a room should still work: %v", err)
	}
	if _, err := Connect(ctx, url, Options{Room: conns[1].Room, Game: 1234}); err == nil || !strings.Contains(err.Error(), "too many connections") {
		t.Errorf("expected too many connections from the one address, got %v", err)
	}

	// leaving makes room
	guest.Close()
	conns[0].Close()
	time.Sleep(200 * time.Millisecond)
	c, err := Connect(ctx, url, Options{Game: 1234})
	if err != nil {
		t.Fatalf("after leaving, there should be room: %v", err)
	}
	c.Close()
}
