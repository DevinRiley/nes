package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// saveFile keeps a game's save in a file next to its ROM, with the
// extension .sav, as other emulators do.
type saveFile string

// saveFileFor is the save file for a ROM.
func saveFileFor(romPath string) saveFile {
	return saveFile(romPath[:len(romPath)-len(filepath.Ext(romPath))] + ".sav")
}

func (f saveFile) Load() ([]byte, error) {
	data, err := os.ReadFile(string(f))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

// Store writes the save to a temporary file, then renames it over the
// last, so a crash while writing can't lose the save.
func (f saveFile) Store(data []byte) error {
	temporary := string(f) + ".tmp"
	if err := os.WriteFile(temporary, data, 0o644); err != nil {
		return err
	}
	return os.Rename(temporary, string(f))
}
