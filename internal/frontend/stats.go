package frontend

import (
	"time"

	"github.com/DevinRiley/nes/netplay"
)

// stats measures how the emulator is keeping up, over each second.
type stats struct {
	start     time.Time
	frames    int
	frameTime time.Duration
	slowest   time.Duration
	slow      int
	netplay   netplay.Stats // the session's stats at the start of the second

	shown shownStats // the last second's
}

// shownStats are the stats for a second, as they're shown.
type shownStats struct {
	frameTime time.Duration // the average time to run a frame
	slowest   time.Duration // the longest update
	slow      int           // updates that took longer than a frame

	// netplay's, per second
	rollbacks        int
	rolledBackFrames int
	waits            int
	skips            int
}

// a frame is 1/60th of a second
const frameTime = time.Second / 60

func (s *stats) addFrame(elapsed time.Duration) {
	s.frames++
	s.frameTime += elapsed
}

// addUpdate counts an update, which can run several frames, or with
// netplay, run frames again after a rollback. When an update takes longer
// than a frame, the window can't keep up, and frames are dropped. Each
// second, it works out the stats to show, using the netplay session's
// stats, if there is one.
func (s *stats) addUpdate(now time.Time, elapsed time.Duration, session *netplay.Session) {
	if elapsed > s.slowest {
		s.slowest = elapsed
	}
	if elapsed > frameTime {
		s.slow++
	}
	if now.Sub(s.start) < time.Second {
		return
	}

	shown := shownStats{slowest: s.slowest, slow: s.slow}
	if s.frames > 0 {
		shown.frameTime = s.frameTime / time.Duration(s.frames)
	}
	if session != nil {
		n := session.Stats()
		shown.rollbacks = n.Rollbacks - s.netplay.Rollbacks
		shown.rolledBackFrames = n.RolledBackFrames - s.netplay.RolledBackFrames
		shown.waits = n.Waits - s.netplay.Waits
		shown.skips = n.Skips - s.netplay.Skips
		s.netplay = n
	}
	*s = stats{start: now, netplay: s.netplay, shown: shown}
}

func milliseconds(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000
}
