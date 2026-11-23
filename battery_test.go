package nes

import "testing"

func TestSaveRAM(t *testing.T) {
	rom := &ROM{PRGData: make([]byte, 0x4000), Battery: true}
	console, err := NewConsole(rom)
	if err != nil {
		t.Fatal(err)
	}
	if !console.HasBattery() {
		t.Fatal("the cartridge should have a battery")
	}

	// a game writes its save to $6000-$7FFF, which goes to the cartridge
	console.Bus.Mapper.Write(0x6000, 0x12)
	console.Bus.Mapper.Write(0x7FFF, 0x34)
	save := console.SaveRAM()
	if len(save) != 0x2000 || save[0] != 0x12 || save[0x1FFF] != 0x34 {
		t.Fatal("the save should be the cartridge's RAM")
	}
	// it's a copy
	save[0] = 0
	if console.Bus.Mapper.Read(0x6000) != 0x12 {
		t.Error("changing the save shouldn't change the cartridge's RAM")
	}

	// and loads into a new console
	fresh, _ := NewConsole(rom)
	if err := fresh.LoadSaveRAM(console.SaveRAM()); err != nil {
		t.Fatal(err)
	}
	if fresh.Bus.Mapper.Read(0x6000) != 0x12 || fresh.Bus.Mapper.Read(0x7FFF) != 0x34 {
		t.Error("the save should load into the cartridge's RAM")
	}
	if err := fresh.LoadSaveRAM(make([]byte, 10)); err == nil {
		t.Error("a save of the wrong size should be rejected")
	}
}
