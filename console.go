package main

// Console wires the CPU, PPU, and cartridge together and keeps their clocks
// in step: the PPU runs 3 dots for every CPU cycle.
type Console struct {
	CPU *CPU
	PPU *PPU
	Bus *Bus
}

func NewConsole(rom *ROM) (*Console, error) {
	mapper, err := NewMapper(rom)
	if err != nil {
		return nil, err
	}

	bus := NewBus(mapper)
	cpu := NewCPU(bus)
	cpu.Reset()

	return &Console{CPU: cpu, PPU: bus.PPU, Bus: bus}, nil
}

// Step runs one CPU instruction (or interrupt), then catches the PPU up.
func (c *Console) Step() {
	start := c.CPU.Cycles

	if c.PPU.TakeNMI() {
		c.CPU.NMI()
	} else {
		c.CPU.Exec()
	}

	// OAM DMA halts the CPU while it copies sprites
	c.CPU.Cycles += c.Bus.DMACycles
	c.Bus.DMACycles = 0

	for i := uint(0); i < (c.CPU.Cycles-start)*3; i++ {
		c.PPU.Step()
	}
}

// StepFrame runs until the PPU finishes drawing a frame.
func (c *Console) StepFrame() {
	frame := c.PPU.Frame
	for c.PPU.Frame == frame {
		c.Step()
	}
}
