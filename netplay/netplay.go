// Package netplay runs a two player game over a network with rollback, the
// technique fighting games use to hide network latency.
//
// Each player runs the whole game. Every frame, a player's own input is
// sent to the other player, and applied a few frames later (the input
// delay), which hides some of the latency. When the other player's input
// for a frame hasn't arrived by the time it's needed, the session guesses
// it's the same as their last input, which it usually is, and runs the
// frame anyway. When the real input arrives and the guess was wrong, the
// session loads the state from before that frame and runs the frames
// since then again, headless, with the right input, then carries on. Your
// own controls never lag; the other player occasionally jumps by a frame
// or two when a guess is corrected.
//
// The session doesn't know anything about the NES: it runs a Game, and
// talks to the other player through a Transport. Both players' games have
// to be deterministic, giving exactly the same results for the same
// inputs, which the session checks by comparing checksums of the state.
//
// See: https://en.wikipedia.org/wiki/Netcode#Rollback
package netplay

import (
	"errors"
)

// Game is what a session runs.
type Game interface {
	// RunFrame runs one frame with both players' inputs. Headless frames
	// are being run again after a rollback, so nobody will see or hear
	// them.
	RunFrame(inputs [2]byte, headless bool)

	// SaveState saves the game's state in a slot, from 0 to StateSlots-1,
	// and LoadState loads the state in a slot.
	SaveState(slot int)
	LoadState(slot int)

	// Checksum returns a checksum of the state saved in a slot, to compare
	// with the other player's.
	Checksum(slot int) uint32
}

// StateSlots is how many saved states a Game needs to keep. It only needs
// the states for frames it might roll back to.
const StateSlots = 16

// Transport sends packets to the other player and receives theirs. Packets
// can be lost, duplicated, or arrive out of order.
type Transport interface {
	Send(packet []byte) error

	// Receive returns the next packet that's arrived from the other player,
	// or nil if there isn't one. It doesn't wait for one.
	Receive() ([]byte, error)
}

// ErrDesync means the players' games have stopped matching, which happens
// if the game isn't deterministic, or the players are running different
// games.
var ErrDesync = errors.New("netplay: the players' games don't match anymore")

// Options configure a session.
type Options struct {
	// Player is 0 for player 1, or 1 for player 2. Both sides must agree.
	Player int

	// InputDelay is how many frames later than they're pressed inputs are
	// applied, which gives them time to reach the other player and makes
	// rollbacks rarer. 0 means none. Both sides must use the same delay.
	InputDelay int

	// MaxRollback is the most frames the session will roll back, up to
	// 14. When the other player's input is later than that, the game waits
	// for it. 0 means the default, 8.
	MaxRollback int
}

// Stats are counts of what a session has done, for showing how netplay is
// going.
type Stats struct {
	Frame            int // the next frame to run
	Rollbacks        int // how many times a guess was wrong
	RolledBackFrames int // frames run again after rollbacks
	LastRollback     int // the frames run again in the last rollback
	Waits            int // updates that waited for the other player
	Skips            int // updates skipped to let the other player catch up
}

// The session keeps this many frames of inputs and states. It has to be
// more than the most frames that can be rolled back, plus the input delay,
// plus the inputs that can be waiting to be acknowledged.
const historySize = 128

// The most inputs sent in one packet
const maxInputsPerPacket = 64

// How often, in frames, players compare checksums
const checksumInterval = 30

// Session is one player's side of a two player game.
type Session struct {
	game      Game
	transport Transport

	player      int
	delay       int
	maxRollback int

	// frame is the next frame to run
	frame int

	// Both players' inputs, by frame. Local inputs are known for frames
	// before localKnown, and the other player's before remoteKnown. Before
	// the input delay, both players' inputs are 0.
	inputs      [2][historySize]byte
	localKnown  int
	remoteKnown int

	// The other player's inputs the session guessed for frames it ran
	// before knowing them, and the earliest frame that has to be run again
	// because a guess was wrong, or -1 if none does
	guesses    [historySize]byte
	rollbackTo int

	// The other player has our inputs for frames before remoteAcked
	remoteAcked int

	// What the other player last told us: the frame they're on, and how
	// far ahead of us they think they are
	remoteFrame     int
	remoteAdvantage int

	// Checksums of the state at the start of every checksumInterval
	// frames, once both players' inputs before it are known, by frame,
	// ours and the other player's
	localChecksums  [historySize]checksum
	remoteChecksums [historySize]checksum
	latestChecksum  checksum // ours, to send
	nextChecksum    int
	desynced        bool

	skippedLast bool
	stats       Stats
}

type checksum struct {
	frame int // -1 for none
	value uint32
}

// NewSession starts a session from frame 0. Both players' games have to
// start in the same state.
func NewSession(game Game, transport Transport, options Options) *Session {
	maxRollback := options.MaxRollback
	if maxRollback == 0 {
		maxRollback = 8
	}
	// the checksum of a frame up to maxRollback+1 frames ago can be needed
	if maxRollback > StateSlots-2 {
		maxRollback = StateSlots - 2
	}
	s := &Session{
		game:           game,
		transport:      transport,
		player:         options.Player,
		delay:          options.InputDelay,
		maxRollback:    maxRollback,
		localKnown:     options.InputDelay,
		remoteKnown:    options.InputDelay,
		rollbackTo:     -1,
		latestChecksum: checksum{frame: -1},
		nextChecksum:   checksumInterval,
	}
	for i := range s.localChecksums {
		s.localChecksums[i].frame = -1
		s.remoteChecksums[i].frame = -1
	}
	return s
}

// Stats returns counts of what the session has done.
func (s *Session) Stats() Stats {
	stats := s.stats
	stats.Frame = s.frame
	return stats
}

// Update runs the next frame with the local player's input, which is
// applied after the input delay. It runs frames again first if the other
// player's input shows a guess was wrong. It returns false if it had to
// wait, instead of running a frame: for the other player's input, when
// it's later than the session will roll back, or for the other player to
// catch up.
func (s *Session) Update(input byte) (bool, error) {
	if err := s.receive(); err != nil {
		return false, err
	}

	ran := false
	switch {
	case s.frame-s.remoteKnown >= s.maxRollback:
		// the other player is too far behind to guess their input
		s.stats.Waits++
	case s.shouldSkip():
		s.stats.Skips++
	default:
		s.inputs[s.player][s.localKnown%historySize] = input
		s.localKnown++

		if s.rollbackTo >= 0 {
			s.rollBack(s.rollbackTo)
			s.rollbackTo = -1
		}
		s.run(false)
		s.updateChecksum()
		ran = true
	}

	if err := s.send(); err != nil {
		return ran, err
	}
	if s.desynced {
		return ran, ErrDesync
	}
	return ran, nil
}

// shouldSkip reports whether this update should be skipped to let the
// other player catch up. Each player is ahead of the other by about half
// the latency, from their own point of view. When one is further ahead
// than the other, they skip an update now and then until it evens out.
func (s *Session) shouldSkip() bool {
	advantage := s.frame - s.remoteFrame
	if advantage-s.remoteAdvantage >= 2 && !s.skippedLast {
		s.skippedLast = true
		return true
	}
	s.skippedLast = false
	return false
}

// run runs the next frame, after saving the state before it.
func (s *Session) run(headless bool) {
	s.game.SaveState(s.frame % StateSlots)

	var inputs [2]byte
	inputs[s.player] = s.inputs[s.player][s.frame%historySize]
	inputs[1-s.player] = s.remoteInput(s.frame)
	s.game.RunFrame(inputs, headless)
	s.frame++
}

// remoteInput returns the other player's input for a frame, or a guess
// that it's the same as their last known input, which is remembered to
// check when the real input arrives.
func (s *Session) remoteInput(frame int) byte {
	remote := 1 - s.player
	if frame < s.remoteKnown {
		return s.inputs[remote][frame%historySize]
	}
	var guess byte
	if s.remoteKnown > 0 {
		guess = s.inputs[remote][(s.remoteKnown-1)%historySize]
	}
	s.guesses[frame%historySize] = guess
	return guess
}

// rollBack loads the state from before a frame, and runs the frames since
// then again, headless.
func (s *Session) rollBack(frame int) {
	frames := s.frame - frame
	s.stats.Rollbacks++
	s.stats.RolledBackFrames += frames
	s.stats.LastRollback = frames

	s.game.LoadState(frame % StateSlots)
	end := s.frame
	s.frame = frame
	for s.frame < end {
		s.run(true)
	}
}

// receive handles the packets that have arrived. When the other player's
// input shows a guess was wrong, it marks the frame to run again from.
func (s *Session) receive() error {
	for {
		data, err := s.transport.Receive()
		if err != nil {
			return err
		}
		if data == nil {
			return nil
		}

		var p packet
		if err := p.decode(data); err != nil {
			continue // not from a session, or garbled
		}

		// Inputs past the ones we know, as long as they continue from them
		remote := 1 - s.player
		for i, input := range p.inputs {
			frame := p.firstFrame + i
			if frame != s.remoteKnown || frame-s.frame >= historySize-s.maxRollback {
				continue
			}
			s.inputs[remote][frame%historySize] = input
			s.remoteKnown++
			wrong := frame < s.frame && input != s.guesses[frame%historySize]
			if wrong && (s.rollbackTo < 0 || frame < s.rollbackTo) {
				s.rollbackTo = frame
			}
		}

		if p.ack > s.remoteAcked {
			s.remoteAcked = p.ack
		}
		if p.frame > s.remoteFrame {
			s.remoteFrame = p.frame
			s.remoteAdvantage = p.advantage
		}
		if p.checksum.frame >= 0 {
			s.remoteChecksums[p.checksum.frame%historySize] = p.checksum
			s.compareChecksums(p.checksum.frame)
		}
	}
}

// updateChecksum works out a checksum of the state at the start of every
// checksumInterval frames, once both players' inputs before it are known,
// so it won't change, and compares it to the other player's.
func (s *Session) updateChecksum() {
	frame := s.nextChecksum
	if frame > s.remoteKnown || frame >= s.frame {
		return
	}
	s.latestChecksum = checksum{frame, s.game.Checksum(frame % StateSlots)}
	s.localChecksums[frame%historySize] = s.latestChecksum
	s.compareChecksums(frame)
	s.nextChecksum += checksumInterval
}

// compareChecksums compares our checksum for a frame with the other
// player's, once both are known.
func (s *Session) compareChecksums(frame int) {
	local := s.localChecksums[frame%historySize]
	remote := s.remoteChecksums[frame%historySize]
	if local.frame == frame && remote.frame == frame && local.value != remote.value {
		s.desynced = true
	}
}

// send sends the other player all our inputs they haven't acknowledged
// yet, along with what they need to stay in sync.
func (s *Session) send() error {
	first := s.remoteAcked
	count := s.localKnown - first
	if count > maxInputsPerPacket {
		count = maxInputsPerPacket
	}
	p := packet{
		firstFrame: first,
		inputs:     make([]byte, count),
		ack:        s.remoteKnown,
		frame:      s.frame,
		advantage:  s.frame - s.remoteFrame,
		checksum:   s.latestChecksum,
	}
	for i := range p.inputs {
		p.inputs[i] = s.inputs[s.player][(first+i)%historySize]
	}
	return s.transport.Send(p.encode())
}
