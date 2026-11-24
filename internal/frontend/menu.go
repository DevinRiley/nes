package frontend

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/DevinRiley/nes"
	"github.com/DevinRiley/nes/images"
)

// Menu is a home screen that lists the ROMs in a directory, to choose one
// with the arrow keys and Enter. Escape quits.
type Menu struct {
	dir  string
	open func(path string) (*Play, error)
	next *Play

	roms     []string // their paths
	selected int
	message  string // why there's nothing to choose, or a ROM didn't open

	background *image.RGBA // everything that doesn't change
	picture    *image.RGBA
}

// The menu is drawn at twice the NES's resolution, so the logo fits at its
// pixel art's size, on the left and right of which there's room to spare.
const (
	menuWidth  = 2 * nes.ScreenWidth
	menuHeight = 2 * visibleLines

	logoScale = 3 // how much bigger than its pixel art the logo's file is
	logoTop   = 20

	menuConsoleTop = 228
	menuListTop    = 262
	menuRowHeight  = 24
	menuRows       = 6
	menuMessageTop = 420
)

// The colors are the web page's, which are the logo's
var (
	night = color.RGBA{0x12, 0x00, 0x0C, 0xFF}
	plum  = color.RGBA{0x2A, 0x0D, 0x24, 0xFF}
	pink  = color.RGBA{0xFF, 0x2A, 0x5A, 0xFF}
	cream = color.RGBA{0xFF, 0xF0, 0xD0, 0xFF}
	muted = color.RGBA{0xBC, 0xC2, 0xDA, 0xFF}
	white = color.RGBA{0xFF, 0xFF, 0xFF, 0xFF}
	black = color.RGBA{0x00, 0x00, 0x00, 0xFF}
)

// NewMenu returns a menu of the .nes files in dir, which plays them by
// opening them with open.
func NewMenu(dir string, open func(path string) (*Play, error)) *Menu {
	return &Menu{
		dir:        dir,
		open:       open,
		background: menuBackground(),
		picture:    image.NewRGBA(image.Rect(0, 0, menuWidth, menuHeight)),
	}
}

// PlayNext plays a game the next time the menu's shown, as though it was
// chosen, to start with a game rather than the menu.
func (m *Menu) PlayNext(play *Play) {
	m.next = play
}

// Show lists the ROMs in the directory again, as they might have changed.
func (m *Menu) Show() {
	m.roms = nil
	m.message = ""
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		m.message = "Put .nes files in " + m.dir + "/,\nor run with a ROM's path"
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".nes") {
			m.roms = append(m.roms, filepath.Join(m.dir, entry.Name()))
		}
	}
	sort.Slice(m.roms, func(i, j int) bool { return strings.ToLower(m.roms[i]) < strings.ToLower(m.roms[j]) })
	if len(m.roms) == 0 {
		m.message = "No .nes files in " + m.dir + "/"
	}
	m.move(0)
}

func (m *Menu) Update() (*Play, error) {
	if m.next != nil {
		play := m.next
		m.next = nil
		return play, nil
	}
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		return nil, ebiten.Termination
	case repeating(ebiten.KeyArrowUp), gamepadJustPressed(nes.ButtonUp):
		m.move(-1)
	case repeating(ebiten.KeyArrowDown), gamepadJustPressed(nes.ButtonDown):
		m.move(1)
	case inpututil.IsKeyJustPressed(ebiten.KeyEnter), inpututil.IsKeyJustPressed(ebiten.KeyX),
		gamepadJustPressed(nes.ButtonA), gamepadJustPressed(nes.ButtonStart):
		return m.choose(), nil
	}
	return nil, nil
}

// move moves the selection up or down the list, staying on it.
func (m *Menu) move(by int) {
	m.selected = max(0, min(len(m.roms)-1, m.selected+by))
}

// choose opens the selected ROM, or if it doesn't open, says why.
func (m *Menu) choose() *Play {
	if len(m.roms) == 0 {
		return nil
	}
	play, err := m.open(m.roms[m.selected])
	if err != nil {
		m.message = err.Error()
		return nil
	}
	return play
}

func (m *Menu) Size() (width, height int) {
	return menuWidth, menuHeight
}

func (m *Menu) Draw(screen *ebiten.Image) {
	m.render()
	screen.WritePixels(m.picture.Pix)
}

// render draws the menu in its picture.
func (m *Menu) render() {
	p := m.picture
	copy(p.Pix, m.background.Pix)

	// the part of the list around the selection
	first := max(0, min(m.selected-menuRows/2, len(m.roms)-menuRows))
	for i := first; i < len(m.roms) && i < first+menuRows; i++ {
		y := menuListTop + (i-first)*menuRowHeight
		name := strings.TrimSuffix(filepath.Base(m.roms[i]), filepath.Ext(m.roms[i]))
		name = shorten(name, 26)
		if i == m.selected {
			// like the web page's buttons, with an outline and a shadow
			const left, width, height = 32, menuWidth - 64, menuRowHeight
			fillRect(p, left+4, y, width, height, black)
			fillRect(p, left, y-4, width, height, black)
			fillRect(p, left+2, y-2, width-4, height-4, pink)
			drawCentered(p, y, name, white)
		} else {
			drawCentered(p, y, name, muted)
		}
	}
	if first > 0 {
		drawText(p, menuWidth-24, menuListTop, "^", muted)
	}
	if first+menuRows < len(m.roms) {
		drawText(p, menuWidth-24, menuListTop+(menuRows-1)*menuRowHeight, "v", muted)
	}

	if m.message != "" {
		// under the list, or in place of it
		lines, y := strings.Split(m.message, "\n"), menuMessageTop
		if len(m.roms) == 0 {
			y = menuListTop + menuRowHeight
		}
		for i, line := range lines {
			drawCentered(p, y+i*menuRowHeight, shorten(line, menuWidth/charSize), pink)
		}
	}
}

// menuBackground draws what doesn't change: the web page's glow, the logo,
// and the console's name.
func menuBackground() *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, menuWidth, menuHeight))
	mix := func(a, b uint8, t float64) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t + 0.5) }
	for y := 0; y < menuHeight; y++ {
		for x := 0; x < menuWidth; x++ {
			dx := (float64(x)/menuWidth - 0.5) / 0.5
			dy := (float64(y)/menuHeight - 0.35) / 0.65
			t := min(1, math.Hypot(dx, dy)/0.99)
			m.SetRGBA(x, y, color.RGBA{mix(plum.R, night.R, t), mix(plum.G, night.G, t), mix(plum.B, night.B, t), 0xFF})
		}
	}

	if logo, err := png.Decode(bytes.NewReader(images.Logo)); err == nil {
		width, height := logo.Bounds().Dx()/logoScale, logo.Bounds().Dy()/logoScale
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				c := color.RGBAModel.Convert(logo.At(x*logoScale, y*logoScale)).(color.RGBA)
				if c.A == 0xFF {
					m.SetRGBA((menuWidth-width)/2+x, logoTop+y, c)
				}
			}
		}
	}
	drawCentered(m, menuConsoleTop, "NES", cream)
	return m
}

// repeating is whether a key was just pressed, or has been held long
// enough to repeat, like a key in a text field.
func repeating(key ebiten.Key) bool {
	const delay, every = 20, 4 // in updates, 60 a second
	held := inpututil.KeyPressDuration(key)
	return held == 1 || (held > delay && (held-delay)%every == 0)
}
