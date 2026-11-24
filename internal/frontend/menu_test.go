package frontend

import (
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestMenuListsROMs(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"b.nes", "A.NES", "notes.txt", "c.nes"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "d.nes"), 0o755); err != nil {
		t.Fatal(err)
	}

	var opened string
	menu := NewMenu(dir, func(path string) (*Play, error) {
		opened = path
		return &Play{}, nil
	})
	menu.Show()
	want := []string{filepath.Join(dir, "A.NES"), filepath.Join(dir, "b.nes"), filepath.Join(dir, "c.nes")}
	if !reflect.DeepEqual(menu.roms, want) {
		t.Fatalf("expected the .nes files, sorted, got %v", menu.roms)
	}

	// the selection stays on the list
	menu.move(-1)
	menu.move(1)
	menu.move(5)
	if menu.choose() == nil || opened != want[2] {
		t.Errorf("expected to open the last ROM, opened %q", opened)
	}
}

func TestMenuWithoutROMs(t *testing.T) {
	menu := NewMenu(filepath.Join(t.TempDir(), "missing"), func(string) (*Play, error) {
		t.Fatal("there's nothing to open")
		return nil, nil
	})
	menu.Show()
	if menu.message == "" || menu.choose() != nil {
		t.Error("expected a message, and nothing to choose")
	}
}

func TestMenuShowsWhyROMsDontOpen(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "broken.nes"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	menu := NewMenu(dir, func(string) (*Play, error) { return nil, errors.New("not a ROM") })
	menu.Show()
	if menu.choose() != nil || menu.message != "not a ROM" {
		t.Errorf("expected the error as the message, got %q", menu.message)
	}
}

func TestMenuPlaysNext(t *testing.T) {
	menu := NewMenu(t.TempDir(), nil)
	play := &Play{}
	menu.PlayNext(play)
	if got, err := menu.Update(); got != play || err != nil {
		t.Error("expected the game to play straight away")
	}
}

// The menu fits whatever it lists, and shows which is selected.
func TestMenuRenders(t *testing.T) {
	menu := NewMenu("roms", nil)
	for i := 0; i < 10; i++ {
		menu.roms = append(menu.roms, fmt.Sprintf("roms/A Game With A Very Long Name Indeed %d.nes", i))
	}
	selectedRow := func() int {
		menu.render()
		for row := 0; row < menuRows; row++ {
			if menu.picture.RGBAAt(menuWidth/2, menuListTop+row*menuRowHeight-2) == pink {
				return row
			}
		}
		return -1
	}
	for _, test := range []struct{ selected, row int }{{0, 0}, {5, 3}, {9, 5}} {
		menu.selected = test.selected
		if row := selectedRow(); row != test.row {
			t.Errorf("game %d should be on row %d, not %d", test.selected, test.row, row)
		}
	}
	menu.roms, menu.message = nil, "Nothing\nhere"
	menu.render()

	// MENU_PNG saves pictures of it, to look at
	if path := os.Getenv("MENU_PNG"); path != "" {
		real := NewMenu("../../roms", nil)
		real.Show()
		real.move(2)
		real.render()
		for name, m := range map[string]*Menu{"menu": real, "empty": menu} {
			var data bytes.Buffer
			png.Encode(&data, m.picture)
			os.WriteFile(filepath.Join(path, "nes-"+name+".png"), data.Bytes(), 0o644)
		}
	}
}
