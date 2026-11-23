package frontend

import (
	"image/color"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/DevinRiley/nes"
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
}

// The menu's text is drawn in Ebitengine's debug font, whose lines are 16
// pixels apart, so 14 fit on the screen: a title, the list, and help.
const (
	menuLineHeight = 16
	menuListTop    = 3 // the line the list starts on
	menuListLines  = 9
)

// The background, from the web page's logo
var menuBackground = color.RGBA{0x12, 0x00, 0x0C, 0xFF}

// NewMenu returns a menu of the .nes files in dir, which plays them by
// opening them with open.
func NewMenu(dir string, open func(path string) (*Play, error)) *Menu {
	return &Menu{dir: dir, open: open}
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

func (m *Menu) Draw(screen *ebiten.Image) {
	screen.Fill(menuBackground)
	line := func(n int, text string) {
		ebitenutil.DebugPrintAt(screen, text, 8, n*menuLineHeight)
	}
	line(0, "SUPER RELAX TURBO")
	line(1, "Choose a game")

	// the part of the list around the selection
	first := max(0, min(m.selected-menuListLines/2, len(m.roms)-menuListLines))
	for i := first; i < len(m.roms) && i < first+menuListLines; i++ {
		marker := "  "
		if i == m.selected {
			marker = "> "
		}
		name := strings.TrimSuffix(filepath.Base(m.roms[i]), filepath.Ext(m.roms[i]))
		line(menuListTop+i-first, marker+name)
	}
	if m.message != "" {
		line(menuListTop, m.message)
	}
	line(13, "Enter to play, Esc to quit")
}

// repeating is whether a key was just pressed, or has been held long
// enough to repeat, like a key in a text field.
func repeating(key ebiten.Key) bool {
	const delay, every = 20, 4 // in updates, 60 a second
	held := inpututil.KeyPressDuration(key)
	return held == 1 || (held > delay && (held-delay)%every == 0)
}
