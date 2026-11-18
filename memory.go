package nes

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
	busState

	Mapper    Mapper
	cartridge *cartridge // the mapper's memory, for reading
	PPU       *PPU
	APU       *APU

	// StartOAMDMA is called when the CPU writes a page number to $4014, to
	// copy that page to the PPU's sprite memory. The CPU's DMA unit does
	// the copying.
	StartOAMDMA func(page byte)

	// syncPPU is called before the CPU reads or writes a PPU register, or
	// writes to the cartridge, to catch the PPU up. See Console.
	syncPPU func()
}

// busState is the console's RAM and controllers, and the last value on the
// bus. Like cpuState, it can be saved by copying it.
type busState struct {
	RAM         [0x0800]byte
	Controller1 Controller
	Controller2 Controller

	openBus byte // the last value read or written
}

func NewBus(mapper Mapper) *Bus {
	return &Bus{Mapper: mapper, cartridge: mapper.memory(), PPU: NewPPU(mapper), APU: NewAPU()}
}

// Read returns what's on the data bus after a read. Addresses that nothing
// responds to leave the bus holding the last value read or written, which
// is called open bus.
// See: https://www.nesdev.org/wiki/Open_bus_behavior
func (bus *Bus) Read(address uint16) byte {
	switch {
	case address < 0x2000:
		bus.openBus = bus.RAM[address&0x07FF]
	case address < 0x4000:
		bus.sync()
		bus.openBus = bus.PPU.ReadRegister(address)
	case address == 0x4015:
		// $4015 is inside the CPU, so reading it doesn't change the bus,
		// and bit 5 isn't driven
		return bus.APU.ReadStatus() | bus.openBus&0x20
	case address == 0x4016:
		// the controllers only drive the low bits
		bus.openBus = bus.openBus&0xE0 | bus.Controller1.Read()
	case address == 0x4017:
		bus.openBus = bus.openBus&0xE0 | bus.Controller2.Read()
	case address < 0x6000:
		// the write only APU registers, and unused cartridge space
	default:
		bus.openBus = bus.cartridge.Read(address)
	}
	return bus.openBus
}

func (bus *Bus) Write(address uint16, value byte) {
	bus.openBus = value

	switch {
	case address < 0x2000:
		bus.RAM[address&0x07FF] = value
	case address < 0x4000:
		bus.sync()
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
		bus.sync()
		bus.Mapper.Write(address, value)
	}
}

func (bus *Bus) sync() {
	if bus.syncPPU != nil {
		bus.syncPPU()
	}
}
