package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/DevinRiley/nes"
)

// The most frames to run in one update when catching up after a stall.
// More would catch up faster, but play noticeably fast-forwarded.
const maxFramesPerUpdate = 2

// TVs hid the top and bottom of the picture (overscan), so games treat
// those lines as scratch space, often with graphics glitches in them. By
// default only the lines a TV would show are drawn.
const overscanLines = 8

// Keyboard controls for controller 1
var keyBindings = map[ebiten.Key]byte{
	ebiten.KeyX:          nes.ButtonA,
	ebiten.KeyZ:          nes.ButtonB,
	ebiten.KeyShiftRight: nes.ButtonSelect,
	ebiten.KeyEnter:      nes.ButtonStart,
	ebiten.KeyArrowUp:    nes.ButtonUp,
	ebiten.KeyArrowDown:  nes.ButtonDown,
	ebiten.KeyArrowLeft:  nes.ButtonLeft,
	ebiten.KeyArrowRight: nes.ButtonRight,
}

// Game runs the console in an Ebitengine window.
type Game struct {
	console *nes.Console
	audio   *audioStream
	pixels  []byte

	// The scanlines to draw
	firstLine int
	lines     int

	// where F5 saves the console's state, and F9 loads it from
	statePath string
}

func (g *Game) Update() error {
	if ebiten.IsKeyPressed(ebiten.KeyEscape) {
		return ebiten.Termination
	}

	var buttons byte
	for key, button := range keyBindings {
		if ebiten.IsKeyPressed(key) {
			buttons |= button
		}
	}
	g.console.SetButtons(1, buttons)

	if inpututil.IsKeyJustPressed(ebiten.KeyF5) {
		if err := saveStateFile(g.console, g.statePath); err != nil {
			fmt.Fprintln(os.Stderr, "saving state:", err)
		} else {
			fmt.Fprintln(os.Stderr, "saved state to", g.statePath)
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF9) {
		if err := loadStateFile(g.console, g.statePath); err != nil {
			fmt.Fprintln(os.Stderr, "loading state:", err)
		} else {
			fmt.Fprintln(os.Stderr, "loaded state from", g.statePath)
		}
	}

	g.runFrames()
	return nil
}

// runFrames runs as many frames as it takes to refill the audio buffer.
// The audio device plays at exactly audioSampleRate, so this paces the
// emulator at the NES's real speed (about 60.1 frames per second), instead
// of the display's 60 updates per second. It returns how many frames ran.
func (g *Game) runFrames() int {
	frames := 0
	for frames < maxFramesPerUpdate && g.audio.Len() < audioBufferTarget {
		g.console.StepFrame()
		frames++
	}
	return frames
}

func (g *Game) Draw(screen *ebiten.Image) {
	g.updatePixels()
	screen.WritePixels(g.pixels)
}

// updatePixels converts the visible lines of the frame to RGBA.
func (g *Game) updatePixels() {
	start := g.firstLine * nes.ScreenWidth
	visible := g.console.FrameBuffer()[start : start+g.lines*nes.ScreenWidth]
	for i, color := range visible {
		rgb := nes.Palette[color&0x3F]
		g.pixels[i*4+0] = rgb[0]
		g.pixels[i*4+1] = rgb[1]
		g.pixels[i*4+2] = rgb[2]
		g.pixels[i*4+3] = 0xFF
	}
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return nes.ScreenWidth, g.lines
}

// newGame returns a game showing the lines a TV would, or all 240 lines
// with overscan.
func newGame(console *nes.Console, overscan bool) *Game {
	stream := &audioStream{}
	console.SetAudioOutput(audioSampleRate, stream.Push)

	game := &Game{
		console:   console,
		audio:     stream,
		firstLine: overscanLines,
		lines:     nes.ScreenHeight - 2*overscanLines,
	}
	if overscan {
		game.firstLine = 0
		game.lines = nes.ScreenHeight
	}
	game.pixels = make([]byte, nes.ScreenWidth*game.lines*4)
	return game
}

// runWindow plays the console in a window, titled after the ROM. Its state
// is saved next to the ROM, with the extension .state.
func runWindow(console *nes.Console, romPath string, overscan bool) error {
	game := newGame(console, overscan)
	game.statePath = strings.TrimSuffix(romPath, filepath.Ext(romPath)) + ".state"

	player, err := audio.NewContext(audioSampleRate).NewPlayer(game.audio)
	if err != nil {
		return err
	}
	// Keep the player's own buffer small, since our buffer already holds
	// enough to cover a late update
	player.SetBufferSize(50 * time.Millisecond)
	player.Play()

	ebiten.SetWindowTitle(filepath.Base(romPath))
	ebiten.SetWindowSize(nes.ScreenWidth*3, game.lines*3)
	return ebiten.RunGame(game)
}
