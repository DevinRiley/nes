package main

import (
	"testing"

	"github.com/DevinRiley/nes"
)

func TestStateFiles(t *testing.T) {
	path := t.TempDir() + "/game.state"
	console := newTestConsole(t)
	console.StepFrame()
	if err := saveStateFile(console, path); err != nil {
		t.Fatal(err)
	}
	saved := *console.FrameBuffer()

	console.FrameBuffer()[0] ^= 0xFF
	if err := loadStateFile(console, path); err != nil {
		t.Fatal(err)
	}
	if *console.FrameBuffer() != saved {
		t.Error("loading the state should restore the frame")
	}
}

// newTestConsole returns a console running a ROM of zeros.
func newTestConsole(t *testing.T) *nes.Console {
	console, err := nes.NewConsole(&nes.ROM{PRGData: make([]byte, 0x4000)})
	if err != nil {
		t.Fatal(err)
	}
	return console
}
