package main

// Console wires the CPU, PPU, and cartridge together and keeps their clocks
// in step: the PPU runs 3 dots for every CPU cycle.
//
// The CPU runs a whole instruction at a time and the PPU catches up
// afterwards. When an instruction touches a PPU register, the PPU is first
// caught up to the cycle of that access, so the CPU sees (and changes) the
// PPU at the right moment instead of at the start of the instruction.
type Console struct {
	CPU *CPU
	PPU *PPU
	Bus *Bus

	// The CPU cycle the PPU has been run up to
	ppuCycle uint
}

func NewConsole(rom *ROM) (*Console, error) {
	mapper, err := NewMapper(rom)
	if err != nil {
		return nil, err
	}

	bus := NewBus(mapper)
	cpu := NewCPU(bus)
	cpu.Reset()

	console := &Console{CPU: cpu, PPU: bus.PPU, Bus: bus, ppuCycle: cpu.Cycles}
	bus.BeforePPUAccess = func() {
		console.runPPUTo(cpu.AccessCycle)
	}

	return console, nil
}

// Step runs one CPU instruction (or interrupt), then catches the PPU up.
func (c *Console) Step() {
	if c.PPU.TakeNMI() {
		c.CPU.NMI()
	} else {
		c.CPU.Exec()
	}

	// OAM DMA halts the CPU while it copies sprites
	c.CPU.Cycles += c.Bus.DMACycles
	c.Bus.DMACycles = 0

	c.runPPUTo(c.CPU.Cycles)
}

// runPPUTo runs the PPU until it reaches the given CPU cycle.
func (c *Console) runPPUTo(cycle uint) {
	for c.ppuCycle < cycle {
		c.PPU.Step()
		c.PPU.Step()
		c.PPU.Step()
		c.ppuCycle++
	}
}

// StepFrame runs until the PPU finishes drawing a frame.
func (c *Console) StepFrame() {
	frame := c.PPU.Frame
	for c.PPU.Frame == frame {
		c.Step()
	}
}
