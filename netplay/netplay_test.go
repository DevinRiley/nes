package netplay

import (
	"errors"
	"math/rand"
	"testing"
)

// fakeGame's state is a hash of all the inputs so far, so any difference
// in inputs, or in their order, changes it.
type fakeGame struct {
	state uint32
	frame int
	slots [StateSlots]struct {
		state uint32
		frame int
	}

	// the state after each frame, the last time it was run
	history map[int]uint32

	// set to make the game stop being deterministic at a frame
	breakAt int
}

func newFakeGame() *fakeGame {
	return &fakeGame{history: map[int]uint32{}, breakAt: -1}
}

func (g *fakeGame) RunFrame(inputs [2]byte, headless bool) {
	g.state = (g.state^uint32(inputs[0])<<8^uint32(inputs[1]))*16777619 + 1
	if g.frame == g.breakAt {
		g.state++
	}
	g.history[g.frame] = g.state
	g.frame++
}

func (g *fakeGame) SaveState(slot int) {
	g.slots[slot].state = g.state
	g.slots[slot].frame = g.frame
}

func (g *fakeGame) LoadState(slot int) {
	g.state = g.slots[slot].state
	g.frame = g.slots[slot].frame
}

func (g *fakeGame) Checksum(slot int) uint32 {
	return g.slots[slot].state
}

// network passes packets between two players, delivering them some ticks
// after they're sent, give or take some jitter, which reorders them, and
// losing some.
type network struct {
	tick    int
	latency int
	jitter  int
	loss    float64
	random  *rand.Rand
	queues  [2][]delivery
}

type delivery struct {
	tick   int
	packet []byte
}

type endpoint struct {
	network *network
	player  int
}

func (e *endpoint) Send(packet []byte) error {
	n := e.network
	if n.random.Float64() < n.loss {
		return nil
	}
	tick := n.tick + n.latency
	if n.jitter > 0 {
		tick += n.random.Intn(2*n.jitter+1) - n.jitter
	}
	queue := &n.queues[1-e.player]
	*queue = append(*queue, delivery{tick, append([]byte{}, packet...)})
	return nil
}

func (e *endpoint) Receive() ([]byte, error) {
	queue := &e.network.queues[e.player]
	for i, d := range *queue {
		if d.tick <= e.network.tick {
			*queue = append((*queue)[:i], (*queue)[i+1:]...)
			return d.packet, nil
		}
	}
	return nil, nil
}

// player is one side of a test game. Its input changes every few frames,
// like a person pressing buttons.
type player struct {
	session *Session
	game    *fakeGame
	random  *rand.Rand
	input   byte
	joinAt  int // the tick the player starts playing
}

func (p *player) update(tick int) error {
	if tick < p.joinAt {
		return nil
	}
	if p.random.Intn(8) == 0 {
		p.input = byte(p.random.Intn(256))
	}
	_, err := p.session.Update(p.input)
	return err
}

type match struct {
	network *network
	players [2]*player
}

func newMatch(latency, jitter int, loss float64, options Options) *match {
	m := &match{network: &network{
		latency: latency,
		jitter:  jitter,
		loss:    loss,
		random:  rand.New(rand.NewSource(1)),
	}}
	for i := range m.players {
		options.Player = i
		game := newFakeGame()
		m.players[i] = &player{
			session: NewSession(game, &endpoint{m.network, i}, options),
			game:    game,
			random:  rand.New(rand.NewSource(int64(i + 2))),
		}
	}
	return m
}

// play runs the match for some ticks, where every tick both players
// update, then stops pressing buttons and plays on until both players
// know all the inputs.
func (m *match) play(t *testing.T, ticks int) {
	t.Helper()
	for tick := 0; tick < ticks+200; tick++ {
		for _, p := range m.players {
			if tick == ticks {
				p.random = rand.New(rand.NewSource(0))
				p.random.Seed(0)
			}
			if err := p.update(tick); err != nil {
				t.Fatalf("tick %d: %v", tick, err)
			}
		}
		m.network.tick++
	}
}

// expectAgreement checks that both players' games went through the same
// states, for every frame they both know all the inputs for.
func (m *match) expectAgreement(t *testing.T) {
	t.Helper()
	a, b := m.players[0], m.players[1]
	confirmed := a.session.remoteKnown
	if b.session.remoteKnown < confirmed {
		confirmed = b.session.remoteKnown
	}
	if confirmed < 100 {
		t.Fatalf("only %d frames were confirmed", confirmed)
	}
	for frame := 0; frame < confirmed && frame < a.session.frame && frame < b.session.frame; frame++ {
		if a.game.history[frame] != b.game.history[frame] {
			t.Fatalf("the players' games differ at frame %d", frame)
		}
	}
}

func TestPlayersAgree(t *testing.T) {
	for _, test := range []struct {
		name       string
		latency    int
		jitter     int
		loss       float64
		inputDelay int
		rollbacks  bool // whether there should be any
	}{
		// with no input delay, the player who updates first has to guess
		{"no latency or input delay", 0, 0, 0, 0, true},
		{"no latency", 0, 0, 0, 1, false},
		{"latency hidden by input delay", 2, 0, 0, 2, false},
		{"latency", 4, 0, 0, 1, true},
		{"jitter and loss", 4, 3, 0.2, 1, true},
		{"terrible network", 6, 5, 0.5, 2, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := newMatch(test.latency, test.jitter, test.loss, Options{InputDelay: test.inputDelay})
			m.play(t, 1000)
			m.expectAgreement(t)

			rollbacks := 0
			for i, p := range m.players {
				stats := p.session.Stats()
				if stats.Frame < 900 {
					t.Errorf("player %d only got to frame %d", i+1, stats.Frame)
				}
				rollbacks += stats.Rollbacks
			}
			if (rollbacks > 0) != test.rollbacks {
				t.Errorf("the players rolled back %d times", rollbacks)
			}
		})
	}
}

func TestRollbacksAreLimited(t *testing.T) {
	// latency longer than the most frames the session will roll back
	m := newMatch(12, 0, 0, Options{InputDelay: 1, MaxRollback: 5})
	maxRollback := 0
	for tick := 0; tick < 500; tick++ {
		for _, p := range m.players {
			if err := p.update(tick); err != nil {
				t.Fatal(err)
			}
			if rollback := p.session.Stats().LastRollback; rollback > maxRollback {
				maxRollback = rollback
			}
		}
		m.network.tick++
	}

	m.expectAgreement(t)
	if maxRollback > 5 {
		t.Error("rolled back too far:", maxRollback)
	}
	if m.players[0].session.Stats().Waits == 0 {
		t.Error("the players should have had to wait for each other")
	}
}

// On a bad enough network, a player's update can learn a guess was wrong,
// but still have to wait for more input, or skip a frame to let the other
// player catch up. The rollback has to happen on the next update instead.
func TestRollbacksWhileWaiting(t *testing.T) {
	for seed := int64(1); seed <= 20; seed++ {
		m := newMatch(6, 6, 0.4, Options{InputDelay: 0, MaxRollback: 3})
		m.network.random = rand.New(rand.NewSource(seed))
		m.play(t, 600)
		m.expectAgreement(t)
	}
}

func TestLatePlayerCatchesUp(t *testing.T) {
	m := newMatch(3, 1, 0, Options{InputDelay: 2})
	m.players[1].joinAt = 40
	m.play(t, 1000)
	m.expectAgreement(t)

	a, b := m.players[0].session.frame, m.players[1].session.frame
	if a-b > 4 || b-a > 4 {
		t.Errorf("the players should end up on about the same frame, got %d and %d", a, b)
	}
	if m.players[0].session.Stats().Waits == 0 {
		t.Error("player 1 should have waited for player 2")
	}
}

func TestDesyncIsDetected(t *testing.T) {
	m := newMatch(2, 0, 0, Options{InputDelay: 1})
	m.players[1].game.breakAt = 200

	var err error
	for tick := 0; tick < 1000 && err == nil; tick++ {
		for _, p := range m.players {
			if err = p.update(tick); err != nil {
				break
			}
		}
		m.network.tick++
	}
	if !errors.Is(err, ErrDesync) {
		t.Error("expected the desync to be detected, got", err)
	}
}

func TestPacketsRoundTrip(t *testing.T) {
	p := packet{
		firstFrame: 1234567,
		inputs:     []byte{1, 2, 3, 255},
		ack:        1234500,
		frame:      1234570,
		advantage:  -3,
		checksum:   checksum{1234530, 0xDEADBEEF},
	}
	var decoded packet
	if err := decoded.decode(p.encode()); err != nil {
		t.Fatal(err)
	}
	if decoded.firstFrame != p.firstFrame || string(decoded.inputs) != string(p.inputs) || decoded.ack != p.ack ||
		decoded.frame != p.frame || decoded.advantage != p.advantage || decoded.checksum != p.checksum {
		t.Errorf("expected %+v, got %+v", p, decoded)
	}

	none := packet{checksum: checksum{frame: -1}}
	if err := decoded.decode(none.encode()); err != nil || decoded.checksum.frame != -1 {
		t.Error("a missing checksum should round trip")
	}

	for _, bad := range [][]byte{nil, {packetVersion}, append(p.encode(), 0), {99, 0, 0}} {
		if err := decoded.decode(bad); err == nil {
			t.Errorf("expected an error decoding %v", bad)
		}
	}
}
