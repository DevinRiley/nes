package netgame

import (
	"math/rand"
	"path/filepath"
	"testing"

	"github.com/DevinRiley/nes"
	"github.com/DevinRiley/nes/netplay"
)

// link passes packets between two players, a few updates after they're
// sent, give or take one, so they arrive out of order sometimes.
type link struct {
	tick   int
	random *rand.Rand
	queues [2][]delivery
}

type delivery struct {
	tick   int
	packet []byte
}

type end struct {
	link   *link
	player int
}

func (e end) Send(packet []byte) error {
	tick := e.link.tick + 3 + e.link.random.Intn(3) - 1
	queue := &e.link.queues[1-e.player]
	*queue = append(*queue, delivery{tick, append([]byte{}, packet...)})
	return nil
}

func (e end) Receive() ([]byte, error) {
	queue := &e.link.queues[e.player]
	for i, d := range *queue {
		if d.tick <= e.link.tick {
			*queue = append((*queue)[:i], (*queue)[i+1:]...)
			return d.packet, nil
		}
	}
	return nil, nil
}

// Two consoles playing each other over a laggy network have to stay in
// the same state, with both players pressing buttons, and rollbacks.
func TestConsolesPlayingEachOtherAgree(t *testing.T) {
	paths := []string{"../../nestest.nes"}
	games, _ := filepath.Glob("../../roms/*.nes")
	paths = append(paths, games...)

	for _, path := range paths {
		path := path
		t.Run(filepath.Base(path), func(t *testing.T) {
			t.Parallel()
			l := &link{random: rand.New(rand.NewSource(1))}
			var consoles [2]*nes.Console
			var sessions [2]*netplay.Session
			for i := range sessions {
				rom, err := nes.LoadROM(path)
				if err != nil {
					t.Fatal(err)
				}
				consoles[i], err = nes.NewConsole(rom)
				if err != nil {
					t.Fatal(err)
				}
				sessions[i] = netplay.NewSession(New(consoles[i]), end{l, i}, netplay.Options{Player: i, InputDelay: 1})
			}

			buttons := []byte{nes.ButtonStart, nes.ButtonRight, nes.ButtonRight | nes.ButtonA, nes.ButtonLeft, nes.ButtonB, 0}
			inputs := rand.New(rand.NewSource(2))
			var held [2]byte
			for tick := 0; tick < 600; tick++ {
				for i, session := range sessions {
					if inputs.Intn(10) == 0 {
						held[i] = buttons[inputs.Intn(len(buttons))]
					}
					if tick >= 500 {
						held[i] = 0 // stop, so both players catch up
					}
					if _, err := session.Update(held[i]); err != nil {
						t.Fatal(err)
					}
				}
				l.tick++
			}

			for i, session := range sessions {
				if session.Stats().Rollbacks == 0 {
					t.Errorf("player %d should have rolled back", i+1)
				}
			}
			if sessions[0].Stats().Frame != sessions[1].Stats().Frame {
				t.Fatal("both players should end on the same frame")
			}
			var states [2]nes.State
			for i, console := range consoles {
				console.SaveState(&states[i])
			}
			if states[0] != states[1] {
				t.Error("both players' consoles should end in the same state")
			}
		})
	}
}

// The player who joins is player 2, so their input goes to controller 2,
// on both players' consoles.
func TestPlayer2UsesController2(t *testing.T) {
	l := &link{random: rand.New(rand.NewSource(1))}
	var consoles [2]*nes.Console
	var sessions [2]*netplay.Session
	for i := range sessions {
		rom, err := nes.LoadROM("../../nestest.nes")
		if err != nil {
			t.Fatal(err)
		}
		consoles[i], _ = nes.NewConsole(rom)
		sessions[i] = netplay.NewSession(New(consoles[i]), end{l, i}, netplay.Options{Player: i, InputDelay: 2})
	}

	// player 1 holds A, player 2 holds right
	held := [2]byte{nes.ButtonA, nes.ButtonRight}
	for tick := 0; tick < 60; tick++ {
		for i, session := range sessions {
			if _, err := session.Update(held[i]); err != nil {
				t.Fatal(err)
			}
		}
		l.tick++
	}

	for i, console := range consoles {
		if console.Bus.Controller1.Buttons != nes.ButtonA || console.Bus.Controller2.Buttons != nes.ButtonRight {
			t.Errorf("player %d's console: expected A on controller 1 and right on controller 2, got %08b and %08b",
				i+1, console.Bus.Controller1.Buttons, console.Bus.Controller2.Buttons)
		}
	}
}
