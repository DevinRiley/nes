package frontend

import (
	"testing"
	"time"

	"github.com/DevinRiley/nes"
	"github.com/DevinRiley/nes/netplay"
)

// pipe is one end of an in-memory connection between two players.
type pipe struct {
	in  chan []byte
	out chan []byte
}

func (p pipe) Send(packet []byte) error {
	p.out <- append([]byte{}, packet...)
	return nil
}

func (p pipe) Receive() ([]byte, error) {
	select {
	case packet := <-p.in:
		return packet, nil
	default:
		return nil, nil
	}
}

func TestNetplayMatch(t *testing.T) {
	a, b := make(chan []byte, 1000), make(chan []byte, 1000)
	ends := []pipe{{in: a, out: b}, {in: b, out: a}}

	var games [2]*game
	for i := range games {
		player, end := i, ends[i]
		games[i] = newGame(newTestConsole(t), Options{Netplay: &Netplay{
			Start: func() (netplay.Transport, netplay.Options, error) {
				return end, netplay.Options{Player: player, InputDelay: 2}, nil
			},
			Waiting: "waiting",
		}}, &audioStream{})
	}

	// the games start in the background
	for _, g := range games {
		for len(g.match.started) == 0 {
			time.Sleep(time.Millisecond)
		}
	}

	for update := 0; update < 300; update++ {
		for i, g := range games {
			g.buttons[0] = byte(update / 20 * (i + 1))
			g.runFrames()
			// the audio player plays what was made
			g.audio.Read(make([]byte, 4*g.audio.Len()))
		}
	}

	for i, g := range games {
		if g.match.err != nil {
			t.Fatalf("player %d: %v", i+1, g.match.err)
		}
		if g.match.session == nil || g.match.session.Stats().Frame < 200 {
			t.Fatalf("player %d's game didn't run", i+1)
		}
	}
	var states [2]nes.State
	for i, g := range games {
		g.console.SaveState(&states[i])
	}
	frames := [2]int{games[0].match.session.Stats().Frame, games[1].match.session.Stats().Frame}
	if frames[0] == frames[1] && states[0] != states[1] {
		t.Error("the players' consoles should match")
	}
}
