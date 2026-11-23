package frontend

import (
	"sync"
)

const (
	audioSampleRate = 44100

	// How many samples to keep buffered ahead of the audio device: about 3
	// NES frames, or 50ms. Lower means less audio latency, but more risk of
	// running dry when an update is late.
	audioBufferTarget = 3 * audioSampleRate / 60

	audioRingSize = 16384
)

// audioStream is a FIFO of samples from the emulator to the audio player.
// The emulator pushes samples from the game loop, and the player reads them
// from its own goroutine as 16-bit stereo PCM.
type audioStream struct {
	mu     sync.Mutex
	ring   [audioRingSize]float32
	read   int
	length int
	last   float32
}

// Push adds a sample. If the buffer is full, the sample is dropped.
func (s *audioStream) Push(sample float32) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.length == audioRingSize {
		return
	}
	s.ring[(s.read+s.length)%audioRingSize] = sample
	s.length++
}

// Clear drops the buffered samples, and goes quiet.
func (s *audioStream) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.length = 0
	s.last = 0
}

// Len returns the number of buffered samples.
func (s *audioStream) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.length
}

// Read implements io.Reader for the audio player, which expects 16-bit
// little endian stereo samples. If the buffer runs dry, it repeats the last
// sample instead of dropping to 0, which would click.
func (s *audioStream) Read(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	frames := len(p) / 4
	for i := 0; i < frames; i++ {
		if s.length > 0 {
			s.last = s.ring[s.read]
			s.read = (s.read + 1) % audioRingSize
			s.length--
		}

		value := toInt16(s.last)
		p[i*4+0] = byte(value)
		p[i*4+1] = byte(value >> 8)
		p[i*4+2] = byte(value)
		p[i*4+3] = byte(value >> 8)
	}

	return frames * 4, nil
}

func toInt16(sample float32) int16 {
	if sample > 1 {
		sample = 1
	} else if sample < -1 {
		sample = -1
	}
	return int16(sample * 32767)
}
