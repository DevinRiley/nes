package nes

import (
	"fmt"
)

type CPU struct {
	cpuState

	Memory Memory
	Debug  bool

	// Clock runs the rest of the console alongside the CPU. Every CPU
	// cycle is exactly one read or write on the bus, and the clock is
	// advanced around each one. It's nil in tests that only need the CPU.
	Clock Clock

	// FillDMC receives the sample byte a DMC DMA read
	FillDMC func(value byte)
}

// cpuState is everything about the CPU that changes as it runs. It's
// plain data, kept apart from the CPU's connections to the rest of the
// console, so it can be saved and restored by copying it. See State.
type cpuState struct {
	PC     uint16
	SP     uint8
	A      uint8
	X      uint8
	Y      uint8
	NFlag  bool // negative flag
	VFlag  bool // overflow flag
	UFlag  bool // unused
	BFlag  bool // technically unused (doesn't exist on hardware processor)
	DFlag  bool // decimal flag - no effect on NES
	IFlag  bool // interrupt disable flag
	ZFlag  bool // zero flag
	CFlag  bool // carry flag
	Cycles uint

	// Interrupt state, sampled at the end of every cycle. See endCycle.
	nmiLine     bool
	needNMI     bool
	prevNeedNMI bool
	runIRQ      bool
	prevRunIRQ  bool

	// DMA, which halts the CPU on its next read cycle. See dma.go.
	needHalt      bool
	needDummyRead bool
	oamDMA        bool
	oamDMAPage    byte
	dmcDMA        bool
	dmcAddress    uint16

	context InstructionContext // the current instruction's operand
}

// Clock is the rest of the console, which runs in lockstep with the CPU.
// StartCycle is called before each bus access and EndCycle after it, so
// the PPU and APU can run partway into the cycle before the CPU's access
// happens. EndCycle returns the levels of the NMI and IRQ lines.
type Clock interface {
	StartCycle()
	EndCycle() (nmi, irq bool)
}

func (cpu *CPU) Print() {
	fmt.Printf("PC: %d SP: %d A: %d X: %d Y: %d, Cycles: %d\n", cpu.PC, cpu.SP, cpu.A, cpu.X, cpu.Y, cpu.Cycles)
}

func (cpu *CPU) PrintTest(instruction Instruction) {
	w0 := fmt.Sprintf("%02X", cpu.Memory.Read(cpu.PC+0))
	w1 := fmt.Sprintf("%02X", cpu.Memory.Read(cpu.PC+1))
	w2 := fmt.Sprintf("%02X", cpu.Memory.Read(cpu.PC+2))
	if instruction.Bytes < 2 {
		w1 = "  "
	}
	if instruction.Bytes < 3 {
		w2 = "  "
	}
	fmt.Printf(
		"%04X  %s %s %s  %s %28s"+
			"A:%02X X:%02X Y:%02X P:%02X SP:%02X PPU:%3d\n",
		cpu.PC, w0, w1, w2, instruction.Assembly, "",
		cpu.A, cpu.X, cpu.Y, cpu.flagsToByte(), cpu.SP, (cpu.Cycles*3)%341)
}

// Step runs one instruction, then the interrupt handler's entry sequence
// if an interrupt was signaled in time.
func (cpu *CPU) Step() {
	cpu.Exec()
	if cpu.prevNeedNMI || cpu.prevRunIRQ {
		cpu.interrupt()
	}
}

// Exec runs one instruction. Instructions take one cycle per bus access,
// including the dummy reads and writes the 6502 makes along the way, so
// the cycle count comes out right without being looked up.
func (cpu *CPU) Exec() {
	if cpu.Debug {
		if instruction := instructions[cpu.Memory.Read(cpu.PC)]; instruction.Exec != nil {
			cpu.PrintTest(instruction)
		}
	}

	opcode := cpu.fetch()
	instruction := &instructions[opcode]
	if instruction.Exec == nil {
		panic(fmt.Sprintf("unimplemented opcode $%02X at $%04X", opcode, cpu.PC-1))
	}

	instruction.Exec(cpu, cpu.address(instruction))
}

// read and write are the CPU's bus accesses, each of which takes a cycle.
// DMA can only halt the CPU on a read.
func (cpu *CPU) read(address uint16) byte {
	if cpu.needHalt {
		cpu.dma(address)
	}
	cpu.startCycle()
	value := cpu.Memory.Read(address)
	cpu.endCycle()
	return value
}

func (cpu *CPU) write(address uint16, value byte) {
	cpu.startCycle()
	cpu.Memory.Write(address, value)
	cpu.endCycle()
}

func (cpu *CPU) startCycle() {
	cpu.Cycles++
	if cpu.Clock != nil {
		cpu.Clock.StartCycle()
	}
}

// endCycle finishes the cycle and samples the interrupt lines. The CPU
// only acts on interrupts between instructions, and it goes by what it saw
// at the end of the instruction's second to last cycle, which is why an
// interrupt that arrives on the last cycle waits for one more instruction.
// See: https://www.nesdev.org/wiki/CPU_interrupts
func (cpu *CPU) endCycle() {
	var nmi, irq bool
	if cpu.Clock != nil {
		nmi, irq = cpu.Clock.EndCycle()
	}

	// NMI is edge triggered, IRQ is level triggered
	cpu.prevNeedNMI = cpu.needNMI
	if nmi && !cpu.nmiLine {
		cpu.needNMI = true
	}
	cpu.nmiLine = nmi

	cpu.prevRunIRQ = cpu.runIRQ
	cpu.runIRQ = irq && !cpu.IFlag
}

// fetch reads the next byte of the instruction stream.
func (cpu *CPU) fetch() byte {
	value := cpu.read(cpu.PC)
	cpu.PC++
	return value
}

func (cpu *CPU) fetch16() uint16 {
	lo := uint16(cpu.fetch())
	hi := uint16(cpu.fetch())
	return hi<<8 | lo
}

// Reset starts the CPU the way the console does at power on: it loads the
// program counter from the reset vector at $FFFC-$FFFD. The reset sequence
// takes 7 cycles, which aren't run on the clock.
// See: https://www.nesdev.org/wiki/CPU_power_up_state
func (cpu *CPU) Reset() {
	cpu.PC = uint16(cpu.Memory.Read(0xFFFD))<<8 | uint16(cpu.Memory.Read(0xFFFC))
	cpu.SP = 0xFD
	cpu.byteToFlags(0x24)
	cpu.Cycles = 7
}

// interrupt runs the 7 cycle sequence that enters an interrupt handler:
// like BRK, it pushes the PC and status flags, but with the B flag clear.
// An NMI (from the PPU at the start of vblank) goes through the vector at
// $FFFA and an IRQ (from the APU or a mapper) through $FFFE. An NMI that
// arrives while an IRQ is being entered takes over, and the IRQ is lost.
// See: https://www.nesdev.org/wiki/CPU_interrupts
func (cpu *CPU) interrupt() {
	cpu.read(cpu.PC)
	cpu.read(cpu.PC)
	cpu.stackPush16(cpu.PC)
	vector := cpu.interruptVector(0xFFFE)
	cpu.stackPush(cpu.flagsToByte()&^0x10 | 0x20)
	cpu.IFlag = true
	cpu.PC = cpu.readVector(vector)
}

// interruptVector returns the vector to use for an IRQ or BRK, unless an
// NMI has been signaled by the time the PC has been pushed, in which case
// the NMI takes over.
func (cpu *CPU) interruptVector(vector uint16) uint16 {
	if cpu.needNMI {
		cpu.needNMI = false
		return 0xFFFA
	}
	return vector
}

func (cpu *CPU) readVector(vector uint16) uint16 {
	lo := uint16(cpu.read(vector))
	hi := uint16(cpu.read(vector + 1))
	return hi<<8 | lo
}

func (cpu *CPU) setZeroFlag(n byte) {
	// set zero flag if input is zero
	cpu.ZFlag = n == 0
}

func (cpu *CPU) setNegativeFlag(n byte) {
	// Set negative flag if input bit 7 is 1
	cpu.NFlag = n&0x80 > 0
}

func (cpu *CPU) setZeroAndNegativeFlags(n byte) {
	cpu.setZeroFlag(n)
	cpu.setNegativeFlag(n)
}
func (cpu *CPU) flagToInt(flag bool) uint8 {
	if flag {
		return 1
	} else {
		return 0
	}
}

func (cpu *CPU) intToFlag(n uint8) bool {
	return n != 0
}

func (cpu *CPU) flagsToByte() byte {
	return (cpu.flagToInt(cpu.NFlag) << 7) |
		(cpu.flagToInt(cpu.VFlag) << 6) |
		(cpu.flagToInt(cpu.UFlag) << 5) |
		(cpu.flagToInt(cpu.BFlag) << 4) |
		(cpu.flagToInt(cpu.DFlag) << 3) |
		(cpu.flagToInt(cpu.IFlag) << 2) |
		(cpu.flagToInt(cpu.ZFlag) << 1) |
		(cpu.flagToInt(cpu.CFlag) << 0)
}

func (cpu *CPU) byteToFlags(flags byte) {
	cpu.NFlag = cpu.intToFlag(flags & 0x80)
	cpu.VFlag = cpu.intToFlag(flags & 0x40)
	cpu.UFlag = cpu.intToFlag(flags & 0x20)
	cpu.BFlag = cpu.intToFlag(flags & 0x10)
	cpu.DFlag = cpu.intToFlag(flags & 0x08)
	cpu.IFlag = cpu.intToFlag(flags & 0x04)
	cpu.ZFlag = cpu.intToFlag(flags & 0x02)
	cpu.CFlag = cpu.intToFlag(flags & 0x01)
}

func (cpu *CPU) stackPush16(value uint16) {
	cpu.stackPush(byte(value >> 8)) // high byte first
	cpu.stackPush(byte(value))      // then the low byte
}

func (cpu *CPU) stackPop16() uint16 {
	lo := cpu.stackPop()
	hi := cpu.stackPop()
	return uint16(hi)<<8 | uint16(lo)

}

func (cpu *CPU) stackPush(value byte) {
	cpu.write(0x100|uint16(cpu.SP), value)
	cpu.SP -= 1
}

func (cpu *CPU) stackPop() byte {
	cpu.SP += 1
	return cpu.read(0x100 | uint16(cpu.SP))
}

// modify applies a read-modify-write operation to the instruction's
// operand, which is either the accumulator or a location in memory, and
// returns the result. The 6502 writes the original value back while it
// works out the result, which hardware registers can notice.
func (cpu *CPU) modify(context *InstructionContext, operation func(byte) byte) byte {
	if context.AddressingMode == Accumulator {
		cpu.A = operation(cpu.A)
		return cpu.A
	}
	value := cpu.read(context.Address)
	cpu.write(context.Address, value)
	result := operation(value)
	cpu.write(context.Address, result)
	return result
}

// address runs the addressing mode's cycles: fetching the instruction's
// operand bytes, reading any pointers, and the dummy reads the 6502 makes
// while it adds an index. It leaves the PC on the next instruction.
func (cpu *CPU) address(instruction *Instruction) *InstructionContext {
	var address uint16
	mode := instruction.AddressingMode

	switch mode {
	case Implied, Accumulator:
		// the 6502 reads the byte after the opcode anyway, and ignores it
		cpu.read(cpu.PC)
	case Immediate:
		address = cpu.PC
		cpu.PC++
	case ZeroPage:
		address = uint16(cpu.fetch())
	case ZeroPageX, ZeroPageY:
		base := cpu.fetch()
		cpu.read(uint16(base)) // while adding the index
		if mode == ZeroPageX {
			address = uint16(base + cpu.X)
		} else {
			address = uint16(base + cpu.Y)
		}
	case Absolute:
		address = cpu.fetch16()
	case AbsoluteX:
		address = cpu.indexed(cpu.fetch16(), cpu.X, instruction)
	case AbsoluteY:
		address = cpu.indexed(cpu.fetch16(), cpu.Y, instruction)
	case IndexedIndirect:
		pointer := cpu.fetch()
		cpu.read(uint16(pointer)) // while adding X
		address = cpu.readPointer(pointer + cpu.X)
	case IndirectIndexed:
		address = cpu.indexed(cpu.readPointer(cpu.fetch()), cpu.Y, instruction)
	case Relative:
		offset := int8(cpu.fetch())
		// converting to int8 first keeps the sign when it's widened
		address = cpu.PC + uint16(offset)
	case Indirect:
		// NOTE: This addressing mode implements a hardware bug. The pointer
		// holds the low byte of the JMP target address and the next address
		// holds the high byte, but if the pointer is at the end of a page
		// ($xxFF), the high byte comes from the start of the same page
		// instead of the next one: a pointer of $10FF reads the low byte
		// from $10FF and the high byte from $1000, not $1100.
		pointer := cpu.fetch16()
		lo := uint16(cpu.read(pointer))
		hi := uint16(cpu.read(pointer&0xFF00 | uint16(byte(pointer)+1))) // this is the bug
		address = hi<<8 | lo
	}

	// reusing one context saves allocating one for every instruction
	cpu.context = InstructionContext{Address: address, AddressingMode: mode}
	return &cpu.context
}

// indexed adds an index to a base address the way the 6502 does: it adds
// to the low byte first and reads from that address while it fixes up the
// high byte. Instructions that only read skip that dummy read when the high
// byte didn't change, which is why they take an extra cycle only when they
// cross a page. Writes and read-modify-writes always make it.
func (cpu *CPU) indexed(base uint16, index byte, instruction *Instruction) uint16 {
	address := base + uint16(index)
	if address&0xFF00 != base&0xFF00 || !instruction.AddCycleOnPageCross {
		cpu.read(base&0xFF00 | address&0x00FF)
	}
	return address
}

// readPointer reads a 16 bit pointer from the zero page. The high byte
// wraps around within the zero page.
func (cpu *CPU) readPointer(address byte) uint16 {
	lo := uint16(cpu.read(uint16(address)))
	hi := uint16(cpu.read(uint16(address + 1)))
	return hi<<8 | lo
}

func NewCPU(memory Memory) *CPU {
	return &CPU{Memory: memory, cpuState: cpuState{SP: 0xFD}}
}
