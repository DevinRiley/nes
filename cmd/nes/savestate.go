package main

import (
	"os"

	"github.com/DevinRiley/nes"
)

// saveStateFile saves the console's state to a file.
func saveStateFile(console *nes.Console, path string) error {
	var state nes.State
	console.SaveState(&state)
	data, err := state.MarshalBinary()
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// loadStateFile loads a state saved by saveStateFile.
func loadStateFile(console *nes.Console, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var state nes.State
	if err := state.UnmarshalBinary(data); err != nil {
		return err
	}
	return console.LoadState(&state)
}
