package frontend

import (
	"errors"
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
