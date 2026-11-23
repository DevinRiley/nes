//go:build js && wasm

package main

import (
	"image/color"
	"syscall/js"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/DevinRiley/nes/internal/frontend"
)

// pageHome is the web page's home screen: the page's own picker, over the
// canvas, where the player chooses a ROM, and how to play. The page passes
// the choice to startNES, which sets up the game in the background, as
// joining a netplay game can wait on the other player.
type pageHome struct {
	games chan setUpGame
}

type setUpGame struct {
	play *frontend.Play
	err  error
}

func newPageHome() *pageHome {
	home := &pageHome{games: make(chan setUpGame, 1)}
	js.Global().Set("startNES", js.FuncOf(home.start))
	return home
}

// start is startNES(name, rom, mode, room, inputDelay), which the page
// calls with a ROM file's name and contents as a Uint8Array, or null to
// borrow the host's, and how to play.
func (h *pageHome) start(this js.Value, args []js.Value) interface{} {
	var rom []byte
	if !args[1].IsNull() {
		rom = make([]byte, args[1].Get("length").Int())
		js.CopyBytesToGo(rom, args[1])
	}
	c := choice{args[0].String(), rom, args[2].String(), args[3].String(), args[4].Int()}
	go func() {
		play, err := setUp(c)
		h.games <- setUpGame{play, err}
	}()
	return nil
}

// Show shows the page's picker again, after a game.
func (h *pageHome) Show() {
	callPage("showPicker")
}

func (h *pageHome) Update() (*frontend.Play, error) {
	select {
	case game := <-h.games:
		if game.err != nil {
			callPage("showError", game.err.Error())
			return nil, nil
		}
		callPage("hidePicker")
		return game.play, nil
	default:
		return nil, nil
	}
}

// Draw leaves the canvas black, under the picker.
func (h *pageHome) Draw(screen *ebiten.Image) {
	screen.Fill(color.Black)
}
