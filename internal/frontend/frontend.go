// Package frontend plays the console in an Ebitengine window. It shows a
// home screen, where a game is chosen, then plays it: it draws the frames,
// plays the audio, reads the keyboard, and paces the emulation, until
// Escape goes back home. On the web, web/shell does this instead.
package frontend

import (
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/DevinRiley/nes"
)

// The window's title on the home screen
const homeTitle = "NES"

// app is what Ebitengine runs: the home screen, or the game chosen on it.
// Ebitengine runs one game, and has one audio context, per program, so the
// app keeps them for its whole life, and switches between home and games.
type app struct {
	home  Home
	audio *audioStream
	game  *game // the game being played, or nil at home
}

// Run shows home, and plays the games chosen on it, until the window is
// closed, or home quits. scale is how many times bigger than the NES's
// picture the window starts, 3 if it's 0, and it can be resized after.
func Run(home Home, scale int) error {
	stream := &audioStream{}
	player, err := audio.NewContext(audioSampleRate).NewPlayer(stream)
	if err != nil {
		return err
	}
	// Keep the player's own buffer small, since our buffer already holds
	// enough to cover a late update
	player.SetBufferSize(50 * time.Millisecond)
	player.Play()

	if scale <= 0 {
		scale = 3
	}
	ebiten.SetWindowTitle(homeTitle)
	ebiten.SetWindowSize(nes.ScreenWidth*scale, visibleLines*scale)
	// the picture is scaled to fit, keeping its shape
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)

	home.Show()
	a := &app{home: home, audio: stream}
	err = ebiten.RunGame(a)
	// closing the window mid-game ends it, storing its save
	if a.game != nil {
		a.game.close()
	}
	return err
}

func (a *app) Update() error {
	if a.game == nil {
		play, err := a.home.Update()
		if play != nil {
			a.start(*play)
		}
		return err
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		a.quit()
		return nil
	}
	return a.game.update()
}

func (a *app) start(play Play) {
	a.audio.Clear()
	a.game = newGame(play.Console, play.Options, a.audio)
	ebiten.SetWindowTitle(play.Options.Title)
}

// quit ends the game, and goes back home.
func (a *app) quit() {
	a.game.close()
	a.game = nil
	a.audio.Clear()
	ebiten.SetWindowTitle(homeTitle)
	a.home.Show()
}

func (a *app) Draw(screen *ebiten.Image) {
	// the screen is still the last one's size, for the frame after going
	// between home and a game
	if width, height := a.Layout(0, 0); screen.Bounds().Dx() != width || screen.Bounds().Dy() != height {
		return
	}
	if a.game != nil {
		a.game.draw(screen)
	} else {
		a.home.Draw(screen)
	}
}

func (a *app) Layout(outsideWidth, outsideHeight int) (int, int) {
	if a.game != nil {
		return nes.ScreenWidth, a.game.lines
	}
	return a.home.Size()
}
