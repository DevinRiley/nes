package frontend

import (
	"bytes"
	"log"
)

// Save keeps a game's save between sessions: the cartridge's battery backed
// RAM, where games like The Legend of Zelda save the player's progress.
// Natively it's a file next to the ROM, and on the web, in the browser.
type Save interface {
	// Load returns the save, or nil if there isn't one yet.
	Load() ([]byte, error)
	Store(data []byte) error
}

// How often to check whether the game's saved, in frames. Games save by
// writing to the cartridge's RAM, at any time, so it's checked about once
// a second, and when the game ends.
const saveCheckFrames = 60

// saver loads a game's save when it starts, and stores it whenever it
// changes.
type saver struct {
	save   Save
	stored []byte // what was last loaded or stored, to tell when it changes
	frames int
}

// newSaver loads a game's save into its console, if the cartridge has a
// battery, returning nil if it doesn't, or there's nowhere to keep it.
func newSaver(g *game) *saver {
	if g.options.Save == nil || !g.console.HasBattery() {
		return nil
	}
	s := &saver{save: g.options.Save}
	data, err := s.save.Load()
	switch {
	case err != nil:
		log.Println("loading the game's save:", err)
	case data != nil:
		if err := g.console.LoadSaveRAM(data); err != nil {
			log.Println("loading the game's save:", err)
		}
	}
	s.stored = g.console.SaveRAM()
	return s
}

// frameRan counts a frame, checking every so often whether the game saved.
func (s *saver) frameRan(g *game) {
	s.frames++
	if s.frames%saveCheckFrames == 0 {
		s.storeIfChanged(g)
	}
}

func (s *saver) storeIfChanged(g *game) {
	ram := g.console.SaveRAM()
	if bytes.Equal(ram, s.stored) {
		return
	}
	if err := s.save.Store(ram); err != nil {
		log.Println("storing the game's save:", err)
		return
	}
	s.stored = ram
}
