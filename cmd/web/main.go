//go:build js && wasm

// Command web is the NES emulator for web pages, built as WebAssembly. It
// defines newNES(rom), which returns an emulator for the page to run a frame
// at a time: the page (web/) shows the picture, plays the sound, reads the
// controls, and runs netplay, with the same code as the other consoles'.
//
// To build it and try it locally, run go run ./cmd/webserver.
package main

import (
	"bytes"
	"syscall/js"

	"github.com/DevinRiley/nes"
)

func main() {
	js.Global().Set("newNES", js.FuncOf(func(this js.Value, args []js.Value) any {
		rom := make([]byte, args[0].Get("length").Int())
		js.CopyBytesToGo(rom, args[0])
		e, err := newEmulator(rom)
		if err != nil {
			return map[string]any{"error": err.Error()}
		}
		return e.object()
	}))
	// the page calls newNES for as long as it's open
	select {}
}

func newConsole(data []byte) (*nes.Console, error) {
	rom, err := nes.ParseROM(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return nes.NewConsole(rom)
}
