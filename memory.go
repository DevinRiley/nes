package main

import (
	"fmt"
)

// Memory is anything the CPU can read from and write to. The CPU only ever
// talks to memory through this interface, which lets the NES bus implement
// mirroring, memory mapped registers, and cartridge mappers.
type Memory interface {
	Read(address uint16) byte
	Write(address uint16, value byte)
}

// Bus implements the NES CPU memory map:
//
//	$0000-$07FF  2KB internal RAM
//	$0800-$1FFF  mirrors of $0000-$07FF
//	$2000-$2007  PPU registers
//	$2008-$3FFF  mirrors of $2000-$2007 (every 8 bytes)
//	$4000-$401F  APU and I/O registers
//	$4020-$FFFF  cartridge space (PRG ROM, PRG RAM, mapper registers)
//
// See: https://www.nesdev.org/wiki/CPU_memory_map
type Bus struct {
	RAM    [0x0800]byte
	Mapper Mapper
}

func NewBus(mapper Mapper) *Bus {
	return &Bus{Mapper: mapper}
}

func (bus *Bus) Read(address uint16) byte {
	switch {
	case address < 0x2000:
		return bus.RAM[address&0x07FF]
	case address < 0x4000:
		// TODO: PPU registers ($2000 + address&0x0007)
		return 0
	case address < 0x4020:
		// TODO: APU and I/O registers
		return 0
	default:
		return bus.Mapper.Read(address)
	}
}

func (bus *Bus) Write(address uint16, value byte) {
	switch {
	case address < 0x2000:
		bus.RAM[address&0x07FF] = value
	case address < 0x4000:
		// TODO: PPU registers ($2000 + address&0x0007)
	case address < 0x4020:
		// TODO: APU and I/O registers
	default:
		bus.Mapper.Write(address, value)
	}
}

// Mapper is the cartridge hardware that decides what lives in the CPU's
// cartridge address space ($4020-$FFFF). Writes to ROM are how many mappers
// receive bank switching commands.
//
// See: https://www.nesdev.org/wiki/Mapper
type Mapper interface {
	Memory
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
// also have 8KB of PRG RAM at $6000-$7FFF.
//
// See: https://www.nesdev.org/wiki/NROM
type NROM struct {
	PRGROM []byte
	PRGRAM [0x2000]byte
}

func NewNROM(rom *ROM) (*NROM, error) {
	if len(rom.PRGData) != 0x4000 && len(rom.PRGData) != 0x8000 {
		return nil, fmt.Errorf("NROM expects 16KB or 32KB of PRG ROM, got %d bytes", len(rom.PRGData))
	}

	return &NROM{PRGROM: rom.PRGData}, nil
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
