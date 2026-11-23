//go:build js && wasm

package main

import (
	"encoding/binary"
	"fmt"
	"syscall/js"

	"github.com/DevinRiley/nes"
	"github.com/DevinRiley/nes/internal/netgame"
)

const (
	sampleRate = 44100

	// The lines a TV would show, leaving out the overscan at the top and
	// bottom
	firstLine = 8
	lines     = nes.ScreenHeight - 2*firstLine
)

// emulator runs a console for a web page.
type emulator struct {
	console *nes.Console
	game    *netgame.Game // the console, with the states netplay rolls back to
	buttons [2]byte

	pixels []byte // the picture, as RGBA
	audio  []byte // 16-bit stereo samples, little endian, since they were last taken
	funcs  []js.Func
}

func newEmulator(rom []byte) (*emulator, error) {
	console, err := newConsole(rom)
	if err != nil {
		return nil, err
	}
	e := &emulator{
		console: console,
		game:    netgame.New(console),
		pixels:  make([]byte, nes.ScreenWidth*lines*4),
	}
	console.SetAudioOutput(sampleRate, func(sample float32) {
		value := uint16(int16(max(-1, min(1, sample)) * 32767))
		e.audio = binary.LittleEndian.AppendUint16(e.audio, value)
		e.audio = binary.LittleEndian.AppendUint16(e.audio, value)
	})
	return e, nil
}

// object returns the emulator as a JavaScript object, which web/nes/nes.ts
// describes. Pictures, sound, and saves are copied to and from Uint8Arrays.
func (e *emulator) object() js.Value {
	object := js.Global().Get("Object").New()
	object.Set("gameId", fmt.Sprintf("%08x", e.console.GameChecksum()))
	object.Set("sampleRate", sampleRate)
	object.Set("width", nes.ScreenWidth)
	object.Set("height", lines)

	method := func(name string, f func(args []js.Value) any) {
		fn := js.FuncOf(func(this js.Value, args []js.Value) any { return f(args) })
		e.funcs = append(e.funcs, fn)
		object.Set(name, fn)
	}
	method("setButtons", func(args []js.Value) any {
		e.buttons[args[0].Int()-1] = byte(args[1].Int())
		return nil
	})
	method("runFrame", func(args []js.Value) any {
		e.game.RunFrame(e.buttons, args[0].Bool())
		return nil
	})
	method("picture", func(args []js.Value) any {
		e.updatePixels()
		js.CopyBytesToJS(args[0], e.pixels)
		return nil
	})
	method("takeAudio", func(args []js.Value) any {
		audio := toJS(e.audio)
		e.audio = e.audio[:0]
		return audio
	})
	method("saveRam", func(args []js.Value) any {
		if !e.console.HasBattery() {
			return toJS(nil)
		}
		return toJS(e.console.SaveRAM())
	})
	method("loadSaveRam", func(args []js.Value) any {
		save := make([]byte, args[0].Get("length").Int())
		js.CopyBytesToGo(save, args[0])
		if err := e.console.LoadSaveRAM(save); err != nil {
			return err.Error()
		}
		return nil
	})
	method("saveState", func(args []js.Value) any {
		e.game.SaveState(args[0].Int())
		return nil
	})
	method("loadState", func(args []js.Value) any {
		e.game.LoadState(args[0].Int())
		return nil
	})
	method("checksum", func(args []js.Value) any {
		return float64(e.game.Checksum(args[0].Int()))
	})
	method("exportState", func(args []js.Value) any {
		var state nes.State
		e.console.SaveState(&state)
		data, err := state.MarshalBinary()
		if err != nil {
			return err.Error()
		}
		return toJS(data)
	})
	method("importState", func(args []js.Value) any {
		data := make([]byte, args[0].Get("length").Int())
		js.CopyBytesToGo(data, args[0])
		var state nes.State
		if err := state.UnmarshalBinary(data); err != nil {
			return err.Error()
		}
		if err := e.console.LoadState(&state); err != nil {
			return err.Error()
		}
		return nil
	})
	method("close", func(args []js.Value) any {
		for _, f := range e.funcs {
			f.Release()
		}
		return nil
	})
	return object
}

// updatePixels converts the visible lines of the frame to RGBA.
func (e *emulator) updatePixels() {
	start := firstLine * nes.ScreenWidth
	for i, color := range e.console.FrameBuffer()[start : start+lines*nes.ScreenWidth] {
		rgb := nes.Palette[color&0x3F]
		copy(e.pixels[i*4:], []byte{rgb[0], rgb[1], rgb[2], 0xFF})
	}
}

func toJS(data []byte) js.Value {
	array := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(array, data)
	return array
}
