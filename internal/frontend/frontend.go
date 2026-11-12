// Package frontend plays a console in an Ebitengine window, or in a canvas
// on a web page when built for WebAssembly: it draws the frames, plays the
// audio, reads the keyboard, and paces the emulation.
package frontend

import (
	"fmt"
	"log"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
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

	options Options
	stats   stats
}

// Options are the settings for Run.
type Options struct {
	Title string

	// Overscan shows all 240 lines, including the top and bottom 8 that
	// TVs hid
	Overscan bool

	// ShowStats shows how long the emulator takes to run a frame, and the
	// frame rate. F3 toggles it.
	ShowStats bool

	// SaveState and LoadState, if they're set, are called when F5 and F9
	// are pressed
	SaveState func() error
	LoadState func() error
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

	if inpututil.IsKeyJustPressed(ebiten.KeyF3) {
		g.options.ShowStats = !g.options.ShowStats
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF5) && g.options.SaveState != nil {
		if err := g.options.SaveState(); err != nil {
			log.Println("saving state:", err)
		} else {
			log.Println("saved state")
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF9) && g.options.LoadState != nil {
		if err := g.options.LoadState(); err != nil {
			log.Println("loading state:", err)
		} else {
			log.Println("loaded state")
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
		start := time.Now()
		g.console.StepFrame()
		g.stats.addFrame(time.Since(start))
		frames++
	}
	return frames
}

// stats keeps the average time the emulator takes to run a frame, over
// the last second.
type stats struct {
	total   time.Duration
	frames  int
	average time.Duration
}

func (s *stats) addFrame(elapsed time.Duration) {
	s.total += elapsed
	s.frames++
	if s.frames == 60 {
		s.average = s.total / 60
		s.total, s.frames = 0, 0
	}
}

func (g *Game) Draw(screen *ebiten.Image) {
	g.updatePixels()
	screen.WritePixels(g.pixels)

	if g.options.ShowStats {
		// a frame has to take less than 16.7ms to keep up
		ms := float64(g.stats.average.Microseconds()) / 1000
		ebitenutil.DebugPrint(screen, fmt.Sprintf("%.1f ms/frame\n%.0f fps", ms, ebiten.ActualTPS()))
	}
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

func newGame(console *nes.Console, options Options) *Game {
	stream := &audioStream{}
	console.SetAudioOutput(audioSampleRate, stream.Push)

	game := &Game{
		console:   console,
		audio:     stream,
		firstLine: overscanLines,
		lines:     nes.ScreenHeight - 2*overscanLines,
		options:   options,
	}
	if options.Overscan {
		game.firstLine = 0
		game.lines = nes.ScreenHeight
	}
	game.pixels = make([]byte, nes.ScreenWidth*game.lines*4)
	return game
}

// Run plays the console until the window is closed or Escape is pressed.
func Run(console *nes.Console, options Options) error {
	game := newGame(console, options)

	player, err := audio.NewContext(audioSampleRate).NewPlayer(game.audio)
	if err != nil {
		return err
	}
	// Keep the player's own buffer small, since our buffer already holds
	// enough to cover a late update
	player.SetBufferSize(50 * time.Millisecond)
	player.Play()

	ebiten.SetWindowTitle(options.Title)
	ebiten.SetWindowSize(nes.ScreenWidth*3, game.lines*3)
	return ebiten.RunGame(game)
}
