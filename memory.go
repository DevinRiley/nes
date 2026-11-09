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

	// StartOAMDMA is called when the CPU writes a page number to $4014, to
	// copy that page to the PPU's sprite memory. The CPU's DMA unit does
	// the copying.
	StartOAMDMA func(page byte)
}

func NewBus(mapper Mapper) *Bus {
	return &Bus{Mapper: mapper, PPU: NewPPU(mapper), APU: NewAPU()}
}

func (bus *Bus) Read(address uint16) byte {
	switch {
	case address < 0x2000:
		return bus.RAM[address&0x07FF]
	case address < 0x4000:
		return bus.PPU.ReadRegister(address)
	case address == 0x4015:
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
		bus.PPU.WriteRegister(address, value)
	case address == 0x4014:
		if bus.StartOAMDMA != nil {
			bus.StartOAMDMA(value)
		}
	case address == 0x4016:
		// both controllers share the strobe line
		bus.Controller1.Write(value)
		bus.Controller2.Write(value)
	case address < 0x4018:
		bus.APU.WriteRegister(address, value)
	case address < 0x4020:
		// unused: CPU test mode registers
	default:
		bus.Mapper.Write(address, value)
	}
}
