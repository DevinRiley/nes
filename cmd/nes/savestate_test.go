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
	saved := console.CPU.Cycles

	console.StepFrame()
	if err := loadStateFile(console, path); err != nil {
		t.Fatal(err)
	}
	if console.CPU.Cycles != saved {
		t.Error("loading the state should put the console back where it was")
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
