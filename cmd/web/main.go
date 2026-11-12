//go:build js && wasm

// Command web runs the emulator in a web page, built as WebAssembly. The
// page (index.html) lets the player choose a ROM, and passes it to
// startNES, which this program defines.
//
// To build it and try it locally, run go run ./cmd/webserver.
package main

import (
	"bytes"
	"log"
	"syscall/js"

	"github.com/DevinRiley/nes"
	"github.com/DevinRiley/nes/internal/frontend"
)

func main() {
	name, data := waitForROM()

	rom, err := nes.ParseROM(bytes.NewReader(data))
	if err != nil {
		showError("That doesn't look like a NES ROM: " + err.Error())
		return
	}
	console, err := nes.NewConsole(rom)
	if err != nil {
		showError(err.Error())
		return
	}

	if err := frontend.Run(console, frontend.Options{Title: name, ShowStats: true}); err != nil {
		log.Println(err)
	}
}

// waitForROM defines startNES(name, bytes) for the page to call with a
// ROM file's name and contents as a Uint8Array, and waits for it.
func waitForROM() (string, []byte) {
	type romFile struct {
		name string
		data []byte
	}
	roms := make(chan romFile, 1)

	start := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		data := make([]byte, args[1].Get("length").Int())
		js.CopyBytesToGo(data, args[1])
		roms <- romFile{args[0].String(), data}
		return nil
	})
	js.Global().Set("startNES", start)

	rom := <-roms
	js.Global().Delete("startNES")
	start.Release()
	return rom.name, rom.data
}

// showError shows a message on the page with its showError function.
func showError(message string) {
	log.Println(message)
	if show := js.Global().Get("showError"); show.Type() == js.TypeFunction {
		show.Invoke(message)
	}
}
