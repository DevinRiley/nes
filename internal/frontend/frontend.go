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
	"github.com/DevinRiley/nes/netplay"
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

	buttons byte   // the buttons held on the keyboard
	match   *match // the netplay game, if there is one
}

// Options are the settings for Run.
type Options struct {
	Title string

	// Scale is how many times bigger than the NES's picture the window
	// starts, 3 if it's 0. The window can be resized after that.
	Scale int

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
}

func (g *Game) Update() error {
	if ebiten.IsKeyPressed(ebiten.KeyEscape) {
		return ebiten.Termination
	}

	g.buttons = 0
	for key, button := range keyBindings {
		if ebiten.IsKeyPressed(key) {
			g.buttons |= button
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
func (g *Game) runFrames() int {
	if g.match != nil {
		return g.runMatchFrames()
	}

	g.console.SetButtons(1, g.buttons)
	frames := 0
	for frames < maxFramesPerUpdate && g.audio.Len() < audioBufferTarget {
		start := time.Now()
		g.console.StepFrame()
		g.stats.addFrame(time.Since(start))
		frames++
	}
	return frames
}

// stats measures how the emulator is keeping up, over each second.
type stats struct {
	start     time.Time
	frames    int
	frameTime time.Duration
	slowest   time.Duration
	slow      int
	netplay   netplay.Stats // the session's stats at the start of the second

	shown shownStats // the last second's
}

// shownStats are the stats for a second, as they're shown.
type shownStats struct {
	frameTime time.Duration // the average time to run a frame
	slowest   time.Duration // the longest update
	slow      int           // updates that took longer than a frame

	// netplay's, per second
	rollbacks        int
	rolledBackFrames int
	waits            int
	skips            int
}

// a frame is 1/60th of a second
const frameTime = time.Second / 60

func (s *stats) addFrame(elapsed time.Duration) {
	s.frames++
	s.frameTime += elapsed
}

// addUpdate counts an update, which can run several frames, or with
// netplay, run frames again after a rollback. When an update takes longer
// than a frame, the window can't keep up, and frames are dropped. Each
// second, it works out the stats to show, using the netplay session's
// stats, if there is one.
func (s *stats) addUpdate(now time.Time, elapsed time.Duration, session *netplay.Session) {
	if elapsed > s.slowest {
		s.slowest = elapsed
	}
	if elapsed > frameTime {
		s.slow++
	}
	if now.Sub(s.start) < time.Second {
		return
	}

	shown := shownStats{slowest: s.slowest, slow: s.slow}
	if s.frames > 0 {
		shown.frameTime = s.frameTime / time.Duration(s.frames)
	}
	if session != nil {
		n := session.Stats()
		shown.rollbacks = n.Rollbacks - s.netplay.Rollbacks
		shown.rolledBackFrames = n.RolledBackFrames - s.netplay.RolledBackFrames
		shown.waits = n.Waits - s.netplay.Waits
		shown.skips = n.Skips - s.netplay.Skips
		s.netplay = n
	}
	*s = stats{start: now, netplay: s.netplay, shown: shown}
}

func milliseconds(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000
}

func (g *Game) Draw(screen *ebiten.Image) {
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
	if options.Netplay != nil {
		game.startMatch(*options.Netplay)
	}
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

	scale := options.Scale
	if scale <= 0 {
		scale = 3
	}
	ebiten.SetWindowTitle(options.Title)
	ebiten.SetWindowSize(nes.ScreenWidth*scale, game.lines*scale)
	// the picture is scaled to fit, keeping its shape
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	return ebiten.RunGame(game)
}
