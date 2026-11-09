package main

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
