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
	RAM         [0x0800]byte
	Mapper      Mapper
	PPU         *PPU
	APU         *APU
	Controller1 Controller
	Controller2 Controller

	// CPU cycles owed for DMA (OAM DMA and DMC sample fetches), which halts
	// the CPU while it runs
	DMACycles uint

	// Called before every PPU and APU register access, so the console can
	// run them up to the moment of the access
	CatchUp func()
}

func NewBus(mapper Mapper) *Bus {
	bus := &Bus{Mapper: mapper, PPU: NewPPU(mapper), APU: NewAPU(), CatchUp: func() {}}
	// Each DMC sample fetch halts the CPU for about 4 cycles
	bus.APU.ReadMemory = func(address uint16) byte {
		bus.DMACycles += 4
		return bus.Read(address)
	}
	return bus
}

func (bus *Bus) Read(address uint16) byte {
	switch {
	case address < 0x2000:
		return bus.RAM[address&0x07FF]
	case address < 0x4000:
		bus.CatchUp()
		return bus.PPU.ReadRegister(address)
	case address == 0x4015:
		bus.CatchUp()
		return bus.APU.ReadStatus()
	case address == 0x4016:
		// the upper bits are open bus, which is usually $40
		return 0x40 | bus.Controller1.Read()
	case address == 0x4017:
		return 0x40 | bus.Controller2.Read()
	case address < 0x4020:
		// the other APU registers are write only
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
		bus.CatchUp()
		bus.PPU.WriteRegister(address, value)
	case address == 0x4014:
		bus.oamDMA(value)
	case address == 0x4016:
		// both controllers share the strobe line
		bus.Controller1.Write(value)
		bus.Controller2.Write(value)
	case address < 0x4018:
		bus.CatchUp()
		bus.APU.WriteRegister(address, value)
	case address < 0x4020:
		// unused: CPU test mode registers
	default:
		bus.Mapper.Write(address, value)
	}
}

// oamDMA copies a 256 byte page of CPU memory ($XX00-$XXFF) into the PPU's
// sprite memory. The CPU is halted for 513 cycles while this happens (514 if
// it starts on an odd cycle, which we don't track).
// See: https://www.nesdev.org/wiki/PPU_registers#OAMDMA
func (bus *Bus) oamDMA(page byte) {
	start := uint16(page) << 8
	for i := uint16(0); i < 256; i++ {
		bus.PPU.WriteOAM(bus.Read(start + i))
	}
	bus.DMACycles += 513
}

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
