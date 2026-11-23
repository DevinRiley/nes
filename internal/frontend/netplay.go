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
	// them, and the session's options, like which player this is, which
	// both players have to agree on. It's called in the background, and
	// until it returns, the window shows Waiting.
	Start   func() (netplay.Transport, netplay.Options, error)
	Waiting string

	// Close, if set, is called when the player quits the game, to leave
	// it, even while Start is still waiting for the other player.
	Close func()
}

// match is a netplay game in progress, or waiting to start.
type match struct {
	options    Netplay
	started    chan startResult
	session    *netplay.Session
	inputDelay int
	err        error
}

type startResult struct {
	transport netplay.Transport
	options   netplay.Options
	err       error
}

func (g *game) startMatch(options Netplay) {
	m := &match{options: options, started: make(chan startResult, 1)}
	g.match = m
	go func() {
		transport, sessionOptions, err := options.Start()
		m.started <- startResult{transport, sessionOptions, err}
	}()
}

// close leaves the match.
func (m *match) close() {
	if m.options.Close != nil {
		m.options.Close()
	}
}

// runMatchFrames runs as many frames of the match as it takes to refill
// the audio buffer, like runFrames, once it's started.
func (g *game) runMatchFrames() int {
	m := g.match
	if m.session == nil && m.err == nil {
		select {
		case result := <-m.started:
			if result.err != nil {
				m.err = result.err
				break
			}
			m.inputDelay = result.options.InputDelay
			m.session = netplay.NewSession(netgame.New(g.console), result.transport, result.options)
		default:
		}
	}
	if m.session == nil || m.err != nil {
		return 0
	}

	frames := 0
	for frames < maxFramesPerUpdate && g.audio.Len() < audioBufferTarget {
		start := time.Now()
		// both controllers here are the one player's
		ran, err := m.session.Update(g.buttons[0] | g.buttons[1])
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
func (g *game) matchStatus() string {
	m := g.match
	switch {
	case m.err != nil:
		return "Netplay stopped: " + m.err.Error()
	case m.session == nil:
		return m.options.Waiting
	case g.options.ShowStats:
		s := g.stats.shown
		perRollback := 0.0
		if s.rollbacks > 0 {
			perRollback = float64(s.rolledBackFrames) / float64(s.rollbacks)
		}
		return fmt.Sprintf("netplay: input delay %d, frame %d\nrollbacks %d/s, %.1f frames each\nwaits %d/s, skips %d/s",
			m.inputDelay, m.session.Stats().Frame, s.rollbacks, perRollback, s.waits, s.skips)
	}
	return ""
}
