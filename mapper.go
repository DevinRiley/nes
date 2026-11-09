package main

import (
	"fmt"
)

// Mapper is the cartridge hardware. It decides what lives in the CPU's
// cartridge address space ($4020-$FFFF) through Read and Write, and in the
// PPU's pattern tables ($0000-$1FFF) through PPURead and PPUWrite. Writes to
// ROM are how many mappers receive bank switching commands, and some
// mappers can change the nametable mirroring at runtime.
//
// See: https://www.nesdev.org/wiki/Mapper
type Mapper interface {
	Memory
	PPURead(address uint16) byte
	PPUWrite(address uint16, value byte)
	Mirroring() Mirroring
}

func NewMapper(rom *ROM) (Mapper, error) {
	switch rom.Mapper {
	case 0:
		return NewNROM(rom)
	default:
		return nil, fmt.Errorf("unsupported mapper %d", rom.Mapper)
	}
}

// NROM (mapper 0) has no bank switching. 16KB or 32KB of PRG ROM is mapped
// at $8000-$FFFF, with a 16KB ROM mirrored into both halves. Some boards
// also have 8KB of PRG RAM at $6000-$7FFF. 8KB of CHR ROM is mapped into
// the PPU's pattern tables, or 8KB of CHR RAM if the ROM has no CHR data.
//
// See: https://www.nesdev.org/wiki/NROM
type NROM struct {
	PRGROM    []byte
	PRGRAM    [0x2000]byte
	CHR       []byte
	CHRIsRAM  bool
	mirroring Mirroring
}

func NewNROM(rom *ROM) (*NROM, error) {
	if len(rom.PRGData) != 0x4000 && len(rom.PRGData) != 0x8000 {
		return nil, fmt.Errorf("NROM expects 16KB or 32KB of PRG ROM, got %d bytes", len(rom.PRGData))
	}

	mapper := &NROM{PRGROM: rom.PRGData, CHR: rom.CHRData, mirroring: rom.Mirroring}

	switch len(rom.CHRData) {
	case 0:
		mapper.CHR = make([]byte, 0x2000)
		mapper.CHRIsRAM = true
	case 0x2000:
	default:
		return nil, fmt.Errorf("NROM expects 8KB of CHR ROM, got %d bytes", len(rom.CHRData))
	}

	return mapper, nil
}

func (m *NROM) Read(address uint16) byte {
	switch {
	case address >= 0x8000:
		return m.PRGROM[int(address-0x8000)%len(m.PRGROM)]
	case address >= 0x6000:
		return m.PRGRAM[address-0x6000]
	default:
		return 0
	}
}

func (m *NROM) Write(address uint16, value byte) {
	// PRG ROM is read only, so only PRG RAM can be written
	if address >= 0x6000 && address < 0x8000 {
		m.PRGRAM[address-0x6000] = value
	}
}

func (m *NROM) PPURead(address uint16) byte {
	return m.CHR[address&0x1FFF]
}

func (m *NROM) PPUWrite(address uint16, value byte) {
	if m.CHRIsRAM {
		m.CHR[address&0x1FFF] = value
	}
}

func (m *NROM) Mirroring() Mirroring {
	return m.mirroring
}
