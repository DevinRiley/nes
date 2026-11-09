package main

import (
	"fmt"
	"testing"
)

// numberedBanks returns size bytes where every byte holds the number of
// the bank it's in, so reads show which bank is mapped.
func numberedBanks(size, bankSize int) []byte {
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i / bankSize)
	}
	return data
}

func expectPRG(t *testing.T, m Mapper, address uint16, bank byte) {
	t.Helper()
	if value := m.Read(address); value != bank {
		t.Errorf("expected PRG bank %d at $%04X, got %d", bank, address, value)
	}
}

func expectCHR(t *testing.T, m Mapper, address uint16, bank byte) {
	t.Helper()
	if value := m.PPURead(address); value != bank {
		t.Errorf("expected CHR bank %d at PPU $%04X, got %d", bank, address, value)
	}
}

func TestNewMapperSelectsMapper(t *testing.T) {
	rom := &ROM{PRGData: make([]byte, 0x8000)}
	for number, expected := range map[uint8]string{0: "*main.NROM", 1: "*main.MMC1", 2: "*main.UxROM", 3: "*main.CNROM", 7: "*main.AxROM"} {
		rom.Mapper = number
		mapper, err := NewMapper(rom)
		if err != nil {
			t.Fatal(err)
		}
		if name := fmt.Sprintf("%T", mapper); name != expected {
			t.Errorf("mapper %d: expected %s, got %s", number, expected, name)
		}
	}
}

func TestCartridgeRejectsEmptyPRG(t *testing.T) {
	if _, err := NewUxROM(&ROM{}); err == nil {
		t.Error("expected an error for a ROM with no PRG data")
	}
}

func TestCHRRAM(t *testing.T) {
	m, _ := NewUxROM(&ROM{PRGData: make([]byte, 0x8000)})
	m.PPUWrite(0x1234, 0x56)
	if value := m.PPURead(0x1234); value != 0x56 {
		t.Error("CHR RAM should be writable, got", value)
	}

	rom, _ := NewCNROM(&ROM{PRGData: make([]byte, 0x8000), CHRData: make([]byte, 0x2000)})
	rom.PPUWrite(0x1234, 0x56)
	if value := rom.PPURead(0x1234); value != 0 {
		t.Error("CHR ROM should not be writable, got", value)
	}
}

func TestUxROM(t *testing.T) {
	m, err := NewUxROM(&ROM{PRGData: numberedBanks(8*0x4000, 0x4000)})
	if err != nil {
		t.Fatal(err)
	}

	expectPRG(t, m, 0x8000, 0)
	expectPRG(t, m, 0xC000, 7)

	m.Write(0x8000, 3)
	expectPRG(t, m, 0x8000, 3)
	expectPRG(t, m, 0xBFFF, 3)
	expectPRG(t, m, 0xFFFF, 7)

	// bank numbers wrap around the size of the ROM
	m.Write(0xFFFF, 9)
	expectPRG(t, m, 0x8000, 1)

	m.Write(0x6000, 0x42)
	if m.Read(0x6000) != 0x42 {
		t.Error("PRG RAM should still work")
	}
}

func TestCNROM(t *testing.T) {
	m, err := NewCNROM(&ROM{PRGData: numberedBanks(0x4000, 0x4000), CHRData: numberedBanks(4*0x2000, 0x2000)})
	if err != nil {
		t.Fatal(err)
	}

	expectPRG(t, m, 0x8000, 0)
	expectPRG(t, m, 0xC000, 0) // 16KB is mirrored
	expectCHR(t, m, 0x0000, 0)

	m.Write(0x8000, 2)
	expectCHR(t, m, 0x0000, 2)
	expectCHR(t, m, 0x1FFF, 2)
}

func TestAxROM(t *testing.T) {
	m, err := NewAxROM(&ROM{PRGData: numberedBanks(4*0x8000, 0x8000)})
	if err != nil {
		t.Fatal(err)
	}

	expectPRG(t, m, 0x8000, 0)
	if m.Mirroring() != SingleScreenLower {
		t.Error("expected single screen mirroring on the lower nametable")
	}

	m.Write(0x8000, 0x12)
	expectPRG(t, m, 0x8000, 2)
	expectPRG(t, m, 0xFFFF, 2)
	if m.Mirroring() != SingleScreenUpper {
		t.Error("bit 4 should select the upper nametable")
	}
}

// writeMMC1 writes a 5-bit value to an MMC1 register one bit at a time.
func writeMMC1(m *MMC1, address uint16, value byte) {
	for i := 0; i < 5; i++ {
		m.Write(address, (value>>i)&0x01)
	}
}

func newTestMMC1(t *testing.T) *MMC1 {
	m, err := NewMMC1(&ROM{PRGData: numberedBanks(8*0x4000, 0x4000), CHRData: numberedBanks(4*0x2000, 0x1000)})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestMMC1PowerOnFixesLastBank(t *testing.T) {
	m := newTestMMC1(t)
	expectPRG(t, m, 0x8000, 0)
	expectPRG(t, m, 0xC000, 7)
}

func TestMMC1PRGModes(t *testing.T) {
	m := newTestMMC1(t)

	// mode 3: switch $8000, fix last bank at $C000
	writeMMC1(m, 0xE000, 5)
	expectPRG(t, m, 0x8000, 5)
	expectPRG(t, m, 0xC000, 7)

	// mode 2: fix first bank at $8000, switch $C000
	writeMMC1(m, 0x8000, 0x08)
	expectPRG(t, m, 0x8000, 0)
	expectPRG(t, m, 0xC000, 5)

	// mode 0: switch 32KB, ignoring the low bit
	writeMMC1(m, 0x8000, 0x00)
	expectPRG(t, m, 0x8000, 4)
	expectPRG(t, m, 0xC000, 5)
}

func TestMMC1CHRModes(t *testing.T) {
	m := newTestMMC1(t)

	// 8KB mode ignores the low bit of CHR bank 0
	writeMMC1(m, 0xA000, 3)
	expectCHR(t, m, 0x0000, 2)
	expectCHR(t, m, 0x1000, 3)

	// 4KB mode switches each half separately
	writeMMC1(m, 0x8000, 0x10|0x0C)
	writeMMC1(m, 0xC000, 6)
	expectCHR(t, m, 0x0000, 3)
	expectCHR(t, m, 0x1000, 6)
}

func TestMMC1Mirroring(t *testing.T) {
	m := newTestMMC1(t)
	for control, expected := range []Mirroring{SingleScreenLower, SingleScreenUpper, Vertical, Horizontal} {
		writeMMC1(m, 0x8000, 0x0C|byte(control))
		if m.Mirroring() != expected {
			t.Errorf("control %d: expected mirroring %d, got %d", control, expected, m.Mirroring())
		}
	}
}

func TestMMC1ResetClearsShiftRegister(t *testing.T) {
	m := newTestMMC1(t)
	writeMMC1(m, 0x8000, 0x08) // PRG mode 2

	// a partial write, then a reset
	m.Write(0xE000, 1)
	m.Write(0xE000, 1)
	m.Write(0x8000, 0x80)

	expectPRG(t, m, 0xC000, 7) // reset restores PRG mode 3
	writeMMC1(m, 0xE000, 2)
	expectPRG(t, m, 0x8000, 2)
}

func TestMMC1PRGRAM(t *testing.T) {
	m := newTestMMC1(t)
	m.Write(0x7FFF, 0x99)
	if m.Read(0x7FFF) != 0x99 {
		t.Error("PRG RAM should be readable and writable")
	}
}

func TestPPUSingleScreenMirroring(t *testing.T) {
	mapper, _ := NewAxROM(&ROM{PRGData: make([]byte, 0x8000)})
	p := NewPPU(mapper)
	p.write(0x2005, 0x01)
	for _, address := range []uint16{0x2405, 0x2805, 0x2C05} {
		if p.read(address) != 0x01 {
			t.Errorf("single screen mirroring should map $%04X to $2005", address)
		}
	}

	mapper.Write(0x8000, 0x10)
	if p.read(0x2005) == 0x01 {
		t.Error("switching to the upper nametable should show different memory")
	}
}
