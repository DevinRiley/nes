//go:build js && wasm

package main

import (
	"errors"
	"fmt"
	"syscall/js"

	"github.com/DevinRiley/nes"
)

// pageSave keeps a game's save in the browser, through the page's saves
// (saves.js), by a key from the game's checksum. Reading it from the
// browser has to wait, which the game loop can't, so it's loaded before
// the game starts, by loadPageSave.
type pageSave struct {
	key    string
	loaded []byte
}

// loadPageSave loads a console's game's save from the browser, waiting
// for it. Without the page's saves, it fails, and the game plays without
// saving.
func loadPageSave(console *nes.Console) (*pageSave, error) {
	saves := js.Global().Get("saves")
	if saves.Type() != js.TypeObject {
		return nil, errors.New("the page can't keep saves")
	}
	save := &pageSave{key: fmt.Sprintf("%08x", console.GameChecksum())}
	value, err := await(saves.Call("load", save.key))
	if err != nil {
		return nil, err
	}
	if !value.IsNull() {
		save.loaded = make([]byte, value.Get("length").Int())
		js.CopyBytesToGo(save.loaded, value)
	}
	return save, nil
}

func (s *pageSave) Load() ([]byte, error) {
	return s.loaded, nil
}

// Store sends the save to the browser, without waiting.
func (s *pageSave) Store(data []byte) error {
	array := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(array, data)
	js.Global().Get("saves").Call("store", s.key, array)
	return nil
}

// await waits for a JavaScript promise, returning what it resolves to.
func await(promise js.Value) (js.Value, error) {
	type result struct {
		value js.Value
		err   error
	}
	done := make(chan result, 1)
	resolve := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		done <- result{value: args[0]}
		return nil
	})
	reject := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		done <- result{err: fmt.Errorf("%s", args[0].Call("toString").String())}
		return nil
	})
	defer resolve.Release()
	defer reject.Release()
	promise.Call("then", resolve, reject)
	r := <-done
	return r.value, r.err
}
