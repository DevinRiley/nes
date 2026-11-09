package main

// Console wires the CPU, PPU, APU, and cartridge together and keeps their
// clocks in step: the PPU runs 3 dots and the APU 1 cycle for every CPU
// cycle.
//
// Every CPU cycle is one bus access, and the console is the CPU's Clock: it
// runs the PPU and APU for part of the cycle before the access and the rest
// after, so the CPU sees and changes their registers at the right moment.
type Console struct {
	CPU *CPU
	PPU *PPU
	APU *APU
	Bus *Bus

	// the mapper, if it can raise IRQs
	mapperIRQ irqSource
}

func NewConsole(rom *ROM) (*Console, error) {
	mapper, err := NewMapper(rom)
	if err != nil {
		return nil, err
	}

	bus := NewBus(mapper)
	cpu := NewCPU(bus)
	console := &Console{CPU: cpu, PPU: bus.PPU, APU: bus.APU, Bus: bus}
	console.mapperIRQ, _ = mapper.(irqSource)

	cpu.Clock = console
	cpu.FillDMC = bus.APU.FillDMC
	bus.APU.StartDMA = cpu.StartDMCDMA
	bus.StartOAMDMA = cpu.StartOAMDMA
	cpu.Reset()

	return console, nil
}

// StartCycle runs the part of a CPU cycle before its bus access: 2 of the
// 3 PPU dots, and the APU.
func (c *Console) StartCycle() {
	c.PPU.Step()
	c.PPU.Step()
	c.APU.Step()
}

// EndCycle runs the rest of the CPU cycle and reports the interrupt lines.
// The APU and the cartridge share the IRQ line.
func (c *Console) EndCycle() (nmi, irq bool) {
	c.PPU.Step()
	irq = c.APU.IRQ()
	if c.mapperIRQ != nil && c.mapperIRQ.IRQ() {
		irq = true
	}
	return c.PPU.NMILine(), irq
}

// Step runs one CPU instruction, and an interrupt if one is pending.
func (c *Console) Step() {
	c.CPU.Step()
}

// StepFrame runs until the PPU finishes drawing a frame.
func (c *Console) StepFrame() {
	frame := c.PPU.Frame
	for c.PPU.Frame == frame {
		c.Step()
	}
}
