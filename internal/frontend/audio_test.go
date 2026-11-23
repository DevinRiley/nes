package frontend

import (
	"testing"
)

func TestAudioStreamReadsStereo16Bit(t *testing.T) {
	s := &audioStream{}
	s.Push(0.5)
	s.Push(-1.5) // clamped to -1

	p := make([]byte, 8)
	if n, _ := s.Read(p); n != 8 {
		t.Fatal("expected to read 2 stereo frames, got bytes:", n)
	}

	left := int16(uint16(p[0]) | uint16(p[1])<<8)
	right := int16(uint16(p[2]) | uint16(p[3])<<8)
	if left != 16383 || right != 16383 {
		t.Errorf("expected 16383 in both channels, got %d %d", left, right)
	}
	if value := int16(uint16(p[4]) | uint16(p[5])<<8); value != -32767 {
		t.Error("expected clamped -32767, got", value)
	}
	if s.Len() != 0 {
		t.Error("samples should be consumed, got", s.Len())
	}
}

func TestAudioStreamHoldsLastSampleWhenEmpty(t *testing.T) {
	s := &audioStream{}
	s.Push(0.25)

	p := make([]byte, 12)
	s.Read(p)

	for frame := 0; frame < 3; frame++ {
		if value := int16(uint16(p[frame*4]) | uint16(p[frame*4+1])<<8); value != 8191 {
			t.Errorf("frame %d: expected the last sample repeated, got %d", frame, value)
		}
	}
}

func TestAudioStreamReadsWholeFramesOnly(t *testing.T) {
	s := &audioStream{}
	if n, _ := s.Read(make([]byte, 6)); n != 4 {
		t.Error("expected to read one 4 byte frame, got bytes:", n)
	}
}

func TestAudioStreamDropsSamplesWhenFull(t *testing.T) {
	s := &audioStream{}
	for i := 0; i < audioRingSize+10; i++ {
		s.Push(0)
	}
	if s.Len() != audioRingSize {
		t.Error("expected a full buffer, got", s.Len())
	}
}

// The audio player consumes samples at a steady rate, so the game should run
// however many frames keep the buffer at its target.
func TestGameRunsFramesToKeepAudioBuffered(t *testing.T) {
	game := newGame(newTestConsole(t), Options{}, &audioStream{})

	// an empty buffer catches up, but no more than maxFramesPerUpdate at once
	if frames := game.runFrames(); frames != maxFramesPerUpdate {
		t.Errorf("expected %d frames to fill an empty buffer, got %d", maxFramesPerUpdate, frames)
	}
	for game.audio.Len() < audioBufferTarget {
		game.runFrames()
	}

	if frames := game.runFrames(); frames != 0 {
		t.Error("a full buffer should not run any frames, got", frames)
	}

	// the player plays one frame's worth of audio
	game.audio.Read(make([]byte, 4*audioSampleRate/60))
	if frames := game.runFrames(); frames != 1 {
		t.Error("expected 1 frame to refill one frame of audio, got", frames)
	}
}
