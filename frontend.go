package main

import (
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
)

// The most frames to run in one update when catching up after a stall.
// More would catch up faster, but play noticeably fast-forwarded.
const maxFramesPerUpdate = 2

// The NES generates its colors as an NTSC signal rather than RGB, so there
// is no single "correct" palette. This is a commonly used approximation.
// See: https://www.nesdev.org/wiki/PPU_palettes
var nesPalette = [64][3]byte{
	{84, 84, 84}, {0, 30, 116}, {8, 16, 144}, {48, 0, 136}, {68, 0, 100}, {92, 0, 48}, {84, 4, 0}, {60, 24, 0},
	{32, 42, 0}, {8, 58, 0}, {0, 64, 0}, {0, 60, 0}, {0, 50, 60}, {0, 0, 0}, {0, 0, 0}, {0, 0, 0},
	{152, 150, 152}, {8, 76, 196}, {48, 50, 236}, {92, 30, 228}, {136, 20, 176}, {160, 20, 100}, {152, 34, 32}, {120, 60, 0},
	{84, 90, 0}, {40, 114, 0}, {8, 124, 0}, {0, 118, 40}, {0, 102, 120}, {0, 0, 0}, {0, 0, 0}, {0, 0, 0},
	{236, 238, 236}, {76, 154, 236}, {120, 124, 236}, {176, 98, 236}, {228, 84, 236}, {236, 88, 180}, {236, 106, 100}, {212, 136, 32},
	{160, 170, 0}, {116, 196, 0}, {76, 208, 32}, {56, 204, 108}, {56, 180, 204}, {60, 60, 60}, {0, 0, 0}, {0, 0, 0},
	{236, 238, 236}, {168, 204, 236}, {188, 188, 236}, {212, 178, 236}, {236, 174, 236}, {236, 174, 212}, {236, 180, 176}, {228, 196, 144},
	{204, 210, 120}, {180, 222, 120}, {168, 226, 144}, {152, 226, 180}, {160, 214, 228}, {160, 162, 160}, {0, 0, 0}, {0, 0, 0},
}

// TVs hid the top and bottom of the picture (overscan), so games treat
// those lines as scratch space, often with graphics glitches in them. By
// default only the lines a TV would show are drawn.
const overscanLines = 8

// Keyboard controls for controller 1
var keyBindings = map[ebiten.Key]byte{
	ebiten.KeyX:          ButtonA,
	ebiten.KeyZ:          ButtonB,
	ebiten.KeyShiftRight: ButtonSelect,
	ebiten.KeyEnter:      ButtonStart,
	ebiten.KeyArrowUp:    ButtonUp,
	ebiten.KeyArrowDown:  ButtonDown,
	ebiten.KeyArrowLeft:  ButtonLeft,
	ebiten.KeyArrowRight: ButtonRight,
}

// Game runs the console in an Ebitengine window.
type Game struct {
	console *Console
	audio   *audioStream
	pixels  []byte

	// The scanlines to draw
	firstLine int
	lines     int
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
	g.console.Bus.Controller1.Buttons = buttons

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
	start := g.firstLine * ScreenWidth
	visible := g.console.PPU.FrameBuffer[start : start+g.lines*ScreenWidth]
	for i, color := range visible {
		rgb := nesPalette[color&0x3F]
		g.pixels[i*4+0] = rgb[0]
		g.pixels[i*4+1] = rgb[1]
		g.pixels[i*4+2] = rgb[2]
		g.pixels[i*4+3] = 0xFF
	}
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return ScreenWidth, g.lines
}

// newGame returns a game showing the lines a TV would, or all 240 lines
// with overscan.
func newGame(console *Console, overscan bool) *Game {
	stream := &audioStream{}
	console.APU.Output = stream.Push
	console.APU.SetSampleRate(audioSampleRate)

	game := &Game{
		console:   console,
		audio:     stream,
		firstLine: overscanLines,
		lines:     ScreenHeight - 2*overscanLines,
	}
	if overscan {
		game.firstLine = 0
		game.lines = ScreenHeight
	}
	game.pixels = make([]byte, ScreenWidth*game.lines*4)
	return game
}

func runWindow(console *Console, title string, overscan bool) error {
	game := newGame(console, overscan)

	player, err := audio.NewContext(audioSampleRate).NewPlayer(game.audio)
	if err != nil {
		return err
	}
	// Keep the player's own buffer small, since our buffer already holds
	// enough to cover a late update
	player.SetBufferSize(50 * time.Millisecond)
	player.Play()

	ebiten.SetWindowTitle(title)
	ebiten.SetWindowSize(ScreenWidth*3, game.lines*3)
	return ebiten.RunGame(game)
}
