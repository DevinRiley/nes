package nes

import (
	"path/filepath"
	"testing"
)

// BenchmarkGames runs the games in roms/, with input and audio, the way
// the emulator runs when playing. It's also how the profiles the apps are
// built with (default.pgo) are made, which let the compiler optimize the
// code that runs the most:
//
//	go test -run XXX -bench Games -benchtime 10000x -cpuprofile default.pgo
//	cp default.pgo cmd/nes/ && mv default.pgo cmd/web/
func BenchmarkGames(b *testing.B) {
	paths, _ := filepath.Glob("roms/*.nes")
	if len(paths) == 0 {
		b.Skip("no games in roms/")
	}
	for _, path := range paths {
		path := path
		b.Run(filepath.Base(path), func(b *testing.B) {
			rom, err := LoadROM(path)
			if err != nil {
				b.Fatal(err)
			}
			console, err := NewConsole(rom)
			if err != nil {
				b.Fatal(err)
			}
			console.SetAudioOutput(44100, func(float32) {})
			// get past the title screen
			for frame := 0; frame < 300; frame++ {
				console.SetButtons(1, stateTestInput(frame))
				console.StepFrame()
			}

			b.Run("drawing", func(b *testing.B) {
				for frame := 0; frame < b.N; frame++ {
					console.SetButtons(1, stateTestInput(frame))
					console.StepFrame()
				}
			})
			// how netplay runs frames again after a rollback
			b.Run("headless", func(b *testing.B) {
				console.SetHeadless(true)
				defer console.SetHeadless(false)
				for frame := 0; frame < b.N; frame++ {
					console.SetButtons(1, stateTestInput(frame))
					console.StepFrame()
				}
			})
		})
	}
}
