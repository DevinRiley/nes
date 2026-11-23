package main

import (
	"path/filepath"
	"testing"
)

func TestSaveFiles(t *testing.T) {
	rom := filepath.Join(t.TempDir(), "Zelda (USA).nes")
	save := saveFileFor(rom)
	if want := rom[:len(rom)-len(".nes")] + ".sav"; string(save) != want {
		t.Fatalf("expected the save next to the ROM, at %s, got %s", want, save)
	}

	if data, err := save.Load(); data != nil || err != nil {
		t.Fatalf("expected no save yet, got %v, %v", data, err)
	}
	if err := save.Store([]byte{1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	if err := save.Store([]byte{4, 5}); err != nil {
		t.Fatal(err)
	}
	if data, err := save.Load(); err != nil || string(data) != "\x04\x05" {
		t.Fatalf("expected the last save, got %v, %v", data, err)
	}
}
