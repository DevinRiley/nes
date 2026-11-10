package main

import (
	"testing"

	"github.com/DevinRiley/nes"
)

// newTestConsole returns a console running a ROM of zeros.
func newTestConsole(t *testing.T) *nes.Console {
	console, err := nes.NewConsole(&nes.ROM{PRGData: make([]byte, 0x4000)})
	if err != nil {
		t.Fatal(err)
	}
	return console
}

func TestGameCropsOverscan(t *testing.T) {
	game := newGame(newTestConsole(t), false)
	if width, height := game.Layout(0, 0); width != 256 || height != 224 {
		t.Errorf("expected 256x224 without overscan, got %dx%d", width, height)
	}

	// the first line drawn is line 8
	game.console.FrameBuffer()[8*nes.ScreenWidth] = 0x30 // white
	game.updatePixels()
	if game.pixels[0] != nes.Palette[0x30][0] {
		t.Error("expected line 8 at the top of the window")
	}
}

func TestGameShowsOverscan(t *testing.T) {
	game := newGame(newTestConsole(t), true)
	if width, height := game.Layout(0, 0); width != 256 || height != 240 {
		t.Errorf("expected 256x240 with overscan, got %dx%d", width, height)
	}
}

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
