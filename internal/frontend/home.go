package frontend

import (
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/DevinRiley/nes"
)

// Play is a game to play: a console with a game in it, and how to play it.
type Play struct {
	Console *nes.Console
	Options Options
}

// Home is where games are chosen. Run shows it at the start, and after
// each game, when Escape is pressed.
type Home interface {
	// Show is called each time the home screen is shown.
	Show()

	// Update runs a frame of the home screen, returning the game to play
	// once one's been chosen, or ebiten.Termination to quit.
	Update() (*Play, error)

	// Size is the size of the screen Draw draws on.
	Size() (width, height int)
	Draw(screen *ebiten.Image)
}
