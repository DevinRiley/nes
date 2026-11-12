package nes

import (
	"path/filepath"
	"testing"
)

// Running headless has to give exactly the same results, just without
// drawing or audio, or netplay's replayed frames would drift.
func TestHeadlessRunsTheSame(t *testing.T) {
	paths := append(stateTestROMs(),
		filepath.Join(testROMDir, "sprite_hit_tests_2005.10.05/09.timing_basics.nes"),
		filepath.Join(testROMDir, "sprite_hit_tests_2005.10.05/11.edge_timing.nes"))
	for _, path := range paths {
		path := path
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			normal := newStateTestConsole(t, path)
			headless := newStateTestConsole(t, path)
			var normalSamples, headlessSamples int
			normal.SetAudioOutput(44100, func(float32) { normalSamples++ })
			headless.SetAudioOutput(44100, func(float32) { headlessSamples++ })
			headless.SetHeadless(true)

			for frame := 0; frame < 300; frame++ {
				normal.SetButtons(1, stateTestInput(frame))
				headless.SetButtons(1, stateTestInput(frame))
				normal.StepFrame()
				headless.StepFrame()
			}

			var normalState, headlessState State
			normal.SaveState(&normalState)
			headless.SaveState(&headlessState)
			if headlessState.ppu.FrameBuffer != [ScreenWidth * ScreenHeight]byte{} {
				t.Error("headless shouldn't draw")
			}
			if headlessSamples != 0 || normalSamples == 0 {
				t.Errorf("headless shouldn't make audio, got %d samples, and %d normally", headlessSamples, normalSamples)
			}
			normalState.ppu.FrameBuffer = headlessState.ppu.FrameBuffer
			if normalState != headlessState {
				t.Fatal("running headless should leave the console in the same state")
			}

			// the next frame drawn is complete
			headless.SetHeadless(false)
			normal.StepFrame()
			headless.StepFrame()
			if *headless.FrameBuffer() != *normal.FrameBuffer() {
				t.Error("the first frame after running headless should be drawn")
			}
		})
	}
}
