package nes

// Console wires the CPU, PPU, APU, and cartridge together and keeps their
// clocks in step: the PPU runs 3 dots and the APU 1 cycle for every CPU
// cycle.
//
// Every CPU cycle is one bus access, and the console is the CPU's Clock.
// The APU runs a cycle at the start of each one. The PPU is different: it
// falls behind, and catches up only when something could tell the
// difference, which is much faster than stepping it 3 dots at a time. It
// catches up to the exact dot of the CPU's access when the CPU reads or
// writes a PPU register, or writes to the cartridge, which can switch the
// PPU's banks. It also catches up whenever its NMI line, or the
// cartridge's IRQ line, could change, so the CPU sees them change on the
// same cycle it would if the PPU were in step. In lockstep, the PPU runs 2
// dots of each cycle before the CPU's access and the third after it.
type Console struct {
	CPU *CPU
	PPU *PPU
	APU *APU
	Bus *Bus

	// the mapper, if it can raise IRQs, and its IRQ line, which can only
	// change when the PPU runs or the CPU writes to the mapper, so it's
	// only checked when the PPU catches up
	mapperIRQ  irqSource
	mapperLine bool

	// ppuDue is the PPU dot the end of the current CPU cycle is at, which
	// the PPU catches up to. Until the PPU reaches ppuSafe, nothing can
	// tell it's behind; 0 means work it out again. See syncPPU.
	ppuDue  uint64
	ppuSafe uint64
	// for testing: keep the PPU in step every cycle, running it only with
	// Step, as a reference
	lockstep bool

	game    uint32 // a checksum of the ROM, for save states
	battery bool   // the cartridge's RAM is the game's save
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
	console.game = gameChecksum(rom)
	console.battery = rom.Battery

	cpu.Clock = console
	cpu.FillDMC = bus.APU.FillDMC
	bus.APU.StartDMA = cpu.StartDMCDMA
	bus.StartOAMDMA = cpu.StartOAMDMA
	bus.syncPPU = console.syncPPUForAccess
	cpu.Reset()

	return console, nil
}

// StartCycle runs the part of a CPU cycle before its bus access.
func (c *Console) StartCycle() {
	c.ppuDue += 3
	c.APU.Step()
}

// EndCycle runs the rest of the CPU cycle and reports the interrupt lines.
// The APU and the cartridge share the IRQ line.
func (c *Console) EndCycle() (nmi, irq bool) {
	if c.ppuDue > c.ppuSafe || c.lockstep {
		c.syncPPU()
	}
	return c.PPU.NMILine(), c.APU.IRQ() || c.mapperLine
}

// syncPPU catches the PPU up to the end of the current CPU cycle, and works
// out how far it can fall behind from there.
func (c *Console) syncPPU() {
	c.PPU.RunTo(c.ppuDue)
	if c.mapperIRQ != nil {
		c.mapperLine = c.mapperIRQ.IRQ()
	}
	c.ppuSafe = c.PPU.safeUntil()
	if safe, ok := c.Bus.Mapper.(irqPredictor); ok {
		if mapperSafe := c.PPU.dots + safe.dotsBeforeIRQ(); mapperSafe < c.ppuSafe {
			c.ppuSafe = mapperSafe
		}
	}
}

// syncPPUForAccess catches the PPU up to the CPU's access in the current
// cycle, which is 2 of the cycle's 3 dots in, before the CPU reads or
// writes a PPU register, or writes to the cartridge. Either can change
// the PPU's NMI line or the cartridge's IRQ line, or when they can next
// change, so the PPU catches up again at the end of the cycle.
func (c *Console) syncPPUForAccess() {
	c.PPU.RunTo(c.ppuDue - 1)
	c.ppuSafe = 0
}

// SetButtons sets the buttons held on controller 1 or 2, as a combination
// of the Button constants.
func (c *Console) SetButtons(controller int, buttons byte) {
	if controller == 2 {
		c.Bus.Controller2.Buttons = buttons
	} else {
		c.Bus.Controller1.Buttons = buttons
	}
}

// FrameBuffer returns the picture the PPU is drawing: one byte per pixel,
// a row at a time, each an index into Palette. It holds a whole frame
// right after StepFrame.
func (c *Console) FrameBuffer() *[ScreenWidth * ScreenHeight]byte {
	return &c.PPU.FrameBuffer
}

// SetAudioOutput sends the console's audio to output, as samples between
// -1 and 1 at sampleRate.
func (c *Console) SetAudioOutput(sampleRate float64, output func(sample float32)) {
	c.APU.Output = output
	c.APU.SetSampleRate(sampleRate)
}

// GameChecksum identifies the game the console is running, from a checksum
// of the ROM, so netplay can check both players are running the same one.
func (c *Console) GameChecksum() uint32 {
	return c.game
}

// SetHeadless turns drawing frames and making audio off or back on. With
// it on, the console runs exactly the same, but faster, for running frames
// nobody will see or hear, like netplay does when it runs frames again
// after correcting a guess about the other player's input.
func (c *Console) SetHeadless(headless bool) {
	c.syncPPU()
	c.PPU.headless = headless
	c.APU.headless = headless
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
