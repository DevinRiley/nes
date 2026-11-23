package nes

import "fmt"

// Games with a battery in their cartridge keep its 8KB of RAM, at
// $6000-$7FFF, when the console's off, and save the player's progress in
// it. The console's player saves it to keep between sessions, and loads it
// back before the game starts.

// HasBattery is whether the cartridge's RAM has a battery, so it's the
// game's save.
func (c *Console) HasBattery() bool {
	return c.battery
}

// SaveRAM returns a copy of the cartridge's RAM, which, with a battery, is
// the game's save.
func (c *Console) SaveRAM() []byte {
	ram := c.Bus.cartridge.PRGRAM
	return ram[:]
}

// LoadSaveRAM loads the cartridge's RAM, from SaveRAM, before the game
// reads it, so before running any frames.
func (c *Console) LoadSaveRAM(data []byte) error {
	ram := &c.Bus.cartridge.PRGRAM
	if len(data) != len(ram) {
		return fmt.Errorf("a NES save is %d bytes, not %d", len(ram), len(data))
	}
	copy(ram[:], data)
	return nil
}
