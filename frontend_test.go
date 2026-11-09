package main

import "testing"

func TestGameCropsOverscan(t *testing.T) {
	game := newGame(newTestConsole(t), false)
	if width, height := game.Layout(0, 0); width != 256 || height != 224 {
		t.Errorf("expected 256x224 without overscan, got %dx%d", width, height)
	}

	// the first line drawn is line 8
	game.console.PPU.FrameBuffer[8*ScreenWidth] = 0x30 // white
	game.updatePixels()
	if game.pixels[0] != nesPalette[0x30][0] {
		t.Error("expected line 8 at the top of the window")
	}
}

func TestGameShowsOverscan(t *testing.T) {
	game := newGame(newTestConsole(t), true)
	if width, height := game.Layout(0, 0); width != 256 || height != 240 {
		t.Errorf("expected 256x240 with overscan, got %dx%d", width, height)
	}
}
