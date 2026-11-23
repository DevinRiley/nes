package frontend

import (
	"fmt"
	"log"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/DevinRiley/nes"
	"github.com/DevinRiley/nes/netplay"
)

// The most frames to run in one update when catching up after a stall.
// More would catch up faster, but play noticeably fast-forwarded.
const maxFramesPerUpdate = 2

// TVs hid the top and bottom of the picture (overscan), so games treat
// those lines as scratch space, often with graphics glitches in them. By
// default only the lines a TV would show are drawn.
const (
	overscanLines = 8
	visibleLines  = nes.ScreenHeight - 2*overscanLines
)

// Keyboard controls for controller 1, with the first gamepad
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

// Options are how to play a game.
type Options struct {
	Title string

	// Overscan shows all 240 lines, including the top and bottom 8 that
	// TVs hid
	Overscan bool

	// ShowStats shows how long the emulator takes to run a frame, and the
	// frame rate. F3 toggles it.
	ShowStats bool

	// SaveState and LoadState, if they're set, are called when F5 and F9
	// are pressed, except during netplay, where they would make the
	// players' games differ
	SaveState func() error
	LoadState func() error

	// Netplay, if set, plays a two player game over the network
	Netplay *Netplay

	// Save, if set, keeps the game's save, for cartridges with a battery.
	// Netplay games don't use it, so both players' games start the same.
	Save Save
}

// game is a game being played.
type game struct {
	console *nes.Console
	audio   *audioStream
	pixels  []byte

	// The scanlines to draw
	firstLine int
	lines     int

	options Options
	stats   stats

	buttons [2]byte // the buttons held on each controller
	match   *match  // the netplay game, if there is one
	saver   *saver  // keeps the game's save, if it has one
}

// newGame starts playing a console, with its audio going to stream.
func newGame(console *nes.Console, options Options, stream *audioStream) *game {
	console.SetAudioOutput(audioSampleRate, stream.Push)

	g := &game{
		console:   console,
		audio:     stream,
		firstLine: overscanLines,
		lines:     visibleLines,
		options:   options,
	}
	if options.Overscan {
		g.firstLine = 0
		g.lines = nes.ScreenHeight
	}
	g.pixels = make([]byte, nes.ScreenWidth*g.lines*4)
	if options.Netplay != nil {
		g.startMatch(*options.Netplay)
	} else {
		g.saver = newSaver(g)
	}
	return g
}

// close ends the game, storing its save, or leaving the netplay game.
func (g *game) close() {
	if g.saver != nil {
		g.saver.storeIfChanged(g)
	}
	if g.match != nil {
		g.match.close()
	}
}

func (g *game) update() error {
	g.buttons = gamepadButtons()
	for key, button := range keyBindings {
		if ebiten.IsKeyPressed(key) {
			g.buttons[0] |= button
		}
	}

	if inpututil.IsKeyJustPressed(ebiten.KeyF3) {
		g.options.ShowStats = !g.options.ShowStats
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF5) && g.options.SaveState != nil && g.match == nil {
		if err := g.options.SaveState(); err != nil {
			log.Println("saving state:", err)
		} else {
			log.Println("saved state")
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF9) && g.options.LoadState != nil && g.match == nil {
		if err := g.options.LoadState(); err != nil {
			log.Println("loading state:", err)
		} else {
			log.Println("loaded state")
		}
	}

	start := time.Now()
	g.runFrames()
	var session *netplay.Session
	if g.match != nil {
		session = g.match.session
	}
	g.stats.addUpdate(time.Now(), time.Since(start), session)
	return nil
}

// runFrames runs as many frames as it takes to refill the audio buffer.
// The audio device plays at exactly audioSampleRate, so this paces the
// emulator at the NES's real speed (about 60.1 frames per second), instead
// of the display's 60 updates per second. It returns how many frames ran.
func (g *game) runFrames() int {
	if g.match != nil {
		return g.runMatchFrames()
	}

	g.console.SetButtons(1, g.buttons[0])
	g.console.SetButtons(2, g.buttons[1])
	frames := 0
	for frames < maxFramesPerUpdate && g.audio.Len() < audioBufferTarget {
		start := time.Now()
		g.console.StepFrame()
		g.stats.addFrame(time.Since(start))
		frames++
		if g.saver != nil {
			g.saver.frameRan(g)
		}
	}
	return frames
}

func (g *game) draw(screen *ebiten.Image) {
	g.updatePixels()
	screen.WritePixels(g.pixels)

	var text string
	if g.options.ShowStats {
		// a frame has to take less than 16.7ms to keep up
		s := g.stats.shown
		text = fmt.Sprintf("%.1f ms/frame, %.0f fps\nslowest update %.1f ms, %d too slow\n",
			milliseconds(s.frameTime), ebiten.ActualTPS(), milliseconds(s.slowest), s.slow)
	}
	if g.match != nil {
		text += g.matchStatus()
	}
	ebitenutil.DebugPrint(screen, text)
}

// updatePixels converts the visible lines of the frame to RGBA.
func (g *game) updatePixels() {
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
