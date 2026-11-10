package nes

import (
	"os"
	"path/filepath"
	"testing"
)

// stateTestInput is controller input that changes often enough to make
// games do different things.
func stateTestInput(frame int) byte {
	if frame%120 < 4 {
		return ButtonStart
	}
	inputs := []byte{ButtonRight, ButtonRight | ButtonA, ButtonDown | ButtonLeft, ButtonB, 0, ButtonUp | ButtonRight}
	return inputs[(frame/23)%len(inputs)]
}

// stateTestROMs returns ROMs to test save states with: nestest, plus any
// games in roms/, and test ROMs that use IRQs, DMA, MMC3, and the PPU's
// open bus decay, if the test ROMs are there.
func stateTestROMs() []string {
	paths := []string{"nestest.nes"}
	games, _ := filepath.Glob("roms/*.nes")
	paths = append(paths, games...)
	for _, path := range []string{
		"apu_test/rom_singles/7-dmc_basics.nes",
		"cpu_interrupts_v2/rom_singles/4-irq_and_dma.nes",
		"mmc3_test_2/rom_singles/4-scanline_timing.nes",
		"ppu_open_bus/ppu_open_bus.nes",
		"sprdma_and_dmc_dma/sprdma_and_dmc_dma.nes",
		"sprite_overflow_tests/3.Timing.nes",
	} {
		path = filepath.Join(testROMDir, path)
		if _, err := os.Stat(path); err == nil {
			paths = append(paths, path)
		}
	}
	return paths
}

func newStateTestConsole(t *testing.T, path string) *Console {
	rom, err := LoadROM(path)
	if err != nil {
		t.Fatal(err)
	}
	console, err := NewConsole(rom)
	if err != nil {
		t.Fatal(err)
	}
	return console
}

// runAndRecord runs frames frames, starting at frame start, and returns
// the checksum of the whole state after each one.
func runAndRecord(console *Console, start, frames int) []uint32 {
	var state State
	checksums := make([]uint32, frames)
	for i := range checksums {
		console.SetButtons(1, stateTestInput(start+i))
		console.StepFrame()
		console.SaveState(&state)
		checksums[i] = state.Checksum()
	}
	return checksums
}

func expectSameRun(t *testing.T, name string, want, got []uint32) {
	t.Helper()
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s: diverged %d frames after loading", name, i+1)
			return
		}
	}
}

// Loading a state and running with the same input has to produce exactly
// the same frames, or rollback netplay would make the players' games
// drift apart. Any state that's missing from State makes this fail.
func TestLoadStateReplaysExactly(t *testing.T) {
	for _, path := range stateTestROMs() {
		path := path
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			console := newStateTestConsole(t, path)
			for frame := 0; frame < 120; frame++ {
				console.SetButtons(1, stateTestInput(frame))
				console.StepFrame()
			}

			var saved State
			console.SaveState(&saved)
			want := runAndRecord(console, 120, 240)

			// back into the same console, which has moved on since
			if err := console.LoadState(&saved); err != nil {
				t.Fatal(err)
			}
			expectSameRun(t, "same console", want, runAndRecord(console, 120, 240))

			// into a new console, through the binary encoding
			data, err := saved.MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			var decoded State
			if err := decoded.UnmarshalBinary(data); err != nil {
				t.Fatal(err)
			}
			fresh := newStateTestConsole(t, path)
			if err := fresh.LoadState(&decoded); err != nil {
				t.Fatal(err)
			}
			expectSameRun(t, "new console", want, runAndRecord(fresh, 120, 240))
		})
	}
}

func TestLoadStateRejectsOtherGames(t *testing.T) {
	console := newTestConsole(t, 0xEA)
	var state State
	console.SaveState(&state)

	other := newTestConsole(t, 0x4C, 0x00, 0x80)
	if err := other.LoadState(&state); err == nil {
		t.Error("loading a state from a different game should fail")
	}
	if err := other.LoadState(&State{}); err == nil {
		t.Error("loading an empty state should fail")
	}
}

func TestUnmarshalStateRejectsBadData(t *testing.T) {
	var state State
	newTestConsole(t, 0xEA).SaveState(&state)
	data, _ := state.MarshalBinary()

	wrongLayout := append([]byte{}, data...)
	wrongLayout[len(stateHeader)] ^= 0xFF

	for name, bad := range map[string][]byte{
		"empty":        nil,
		"not a state":  []byte("hello, world"),
		"cut short":    data[:len(data)-1],
		"extra bytes":  append(append([]byte{}, data...), 0),
		"wrong layout": wrongLayout,
	} {
		var decoded State
		if err := decoded.UnmarshalBinary(bad); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestStateEncodingRoundTrips(t *testing.T) {
	console := newTestConsole(t, 0xEA, 0x4C, 0x00, 0x80) // NOP, JMP $8000
	console.SetButtons(1, ButtonA)
	for i := 0; i < 3; i++ {
		console.StepFrame()
	}
	var state State
	console.SaveState(&state)

	data, _ := state.MarshalBinary()
	var decoded State
	if err := decoded.UnmarshalBinary(data); err != nil {
		t.Fatal(err)
	}
	if decoded != state {
		t.Error("decoding should give back the same state")
	}
}

func BenchmarkSaveAndLoadState(b *testing.B) {
	console, _ := NewConsole(&ROM{PRGData: make([]byte, 0x8000)})
	var state State
	for i := 0; i < b.N; i++ {
		console.SaveState(&state)
		console.LoadState(&state)
	}
}
