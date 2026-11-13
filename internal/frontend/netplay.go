package frontend

import (
	"fmt"
	"time"

	"github.com/DevinRiley/nes/internal/netgame"
	"github.com/DevinRiley/nes/netplay"
)

// Netplay plays a two player game over the network.
type Netplay struct {
	// Start waits for the other player, and returns the connection to
	// them, and which player this is: 0 for player 1, or 1 for player 2.
	// It's called in the background, and until it returns, the window
	// shows Waiting.
	Start   func() (netplay.Transport, int, error)
	Waiting string

	// InputDelay is how many frames later inputs are applied. Both players
	// have to use the same delay.
	InputDelay int
}

// match is a netplay game in progress, or waiting to start.
type match struct {
	options Netplay
	started chan startResult
	session *netplay.Session
	err     error
}

type startResult struct {
	transport netplay.Transport
	player    int
	err       error
}

func (g *Game) startMatch(options Netplay) {
	m := &match{options: options, started: make(chan startResult, 1)}
	g.match = m
	go func() {
		transport, player, err := options.Start()
		m.started <- startResult{transport, player, err}
	}()
}

// runMatchFrames runs as many frames of the match as it takes to refill
// the audio buffer, like runFrames, once it's started.
func (g *Game) runMatchFrames() int {
	m := g.match
	if m.session == nil && m.err == nil {
		select {
		case result := <-m.started:
			if result.err != nil {
				m.err = result.err
				break
			}
			options := netplay.Options{Player: result.player, InputDelay: m.options.InputDelay}
			m.session = netplay.NewSession(netgame.New(g.console), result.transport, options)
		default:
		}
	}
	if m.session == nil || m.err != nil {
		return 0
	}

	frames := 0
	for frames < maxFramesPerUpdate && g.audio.Len() < audioBufferTarget {
		start := time.Now()
		ran, err := m.session.Update(g.buttons)
		if err != nil {
			m.err = err
			break
		}
		if !ran {
			// waiting for the other player
			break
		}
		g.stats.addFrame(time.Since(start))
		frames++
	}
	return frames
}

// matchStatus is what to show about the match: why it ended, that it's
// waiting to start, or with the stats shown, how netplay is going.
func (g *Game) matchStatus() string {
	m := g.match
	switch {
	case m.err != nil:
		return "Netplay stopped: " + m.err.Error()
	case m.session == nil:
		return m.options.Waiting
	case g.options.ShowStats:
		s := m.session.Stats()
		return fmt.Sprintf("frame %d\nrollbacks %d (last %d frames)\nwaits %d, skips %d",
			s.Frame, s.Rollbacks, s.LastRollback, s.Waits, s.Skips)
	}
	return ""
}
