package main

// Console wires the CPU, PPU, and cartridge together and keeps their clocks
// in step: the PPU runs 3 dots for every CPU cycle.
//
// The CPU runs a whole instruction at a time and the PPU and APU catch up
// afterwards. When an instruction touches a PPU or APU register, they are
// first caught up to the cycle of that access, so the CPU sees (and
// changes) them at the right moment instead of at the start of the
// instruction.
type Console struct {
	CPU *CPU
	PPU *PPU
	APU *APU
	Bus *Bus

	// The CPU cycle the PPU and APU have been run up to
	cycle uint
}

func NewConsole(rom *ROM) (*Console, error) {
	mapper, err := NewMapper(rom)
	if err != nil {
		return nil, err
	}

	bus := NewBus(mapper)
	cpu := NewCPU(bus)
	cpu.Reset()

	console := &Console{CPU: cpu, PPU: bus.PPU, APU: bus.APU, Bus: bus, cycle: cpu.Cycles}
	bus.CatchUp = func() {
		console.runTo(cpu.AccessCycle)
	}

	return console, nil
}

// Step runs one CPU instruction (or interrupt), then catches the PPU and
// APU up.
func (c *Console) Step() {
	switch {
	case c.PPU.TakeNMI():
		c.CPU.NMI()
	case c.APU.IRQ() && !c.CPU.IFlag:
		c.CPU.IRQ()
	default:
		c.CPU.Exec()
	}

	// DMA halts the CPU while it copies sprites or fetches DMC samples
	c.CPU.Cycles += c.Bus.DMACycles
	c.Bus.DMACycles = 0

	c.runTo(c.CPU.Cycles)
}

// runTo runs the PPU and APU until they reach the given CPU cycle.
func (c *Console) runTo(cycle uint) {
	for c.cycle < cycle {
		c.PPU.Step()
		c.PPU.Step()
		c.PPU.Step()
		c.APU.Step()
		c.cycle++
	}
}

// StepFrame runs until the PPU finishes drawing a frame.
func (c *Console) StepFrame() {
	frame := c.PPU.Frame
	for c.PPU.Frame == frame {
		c.Step()
	}
}
