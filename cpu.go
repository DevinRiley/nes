package main

import (
	"fmt"
)

type CPU struct {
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
	// The cycle the current instruction reads or writes its operand on,
	// which for almost every instruction is its last cycle. The console
	// uses this to catch the PPU up before a PPU register access.
	AccessCycle uint
	Memory      Memory
	Debug       bool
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

func (cpu *CPU) Exec() {
	opcode := cpu.Memory.Read(cpu.PC)
	instruction, ok := instructionMap[opcode]
	if !ok {
		panic(fmt.Sprintf("unimplemented opcode $%02X at $%04X", opcode, cpu.PC))
	}

	context := context(cpu, opcode)

	if cpu.Debug {
		cpu.PrintTest(instruction)
	}

	cycles := instruction.Cycles
	if context.PageCrossed && instruction.AddCycleOnPageCross {
		cycles += 1
	}
	cpu.AccessCycle = cpu.Cycles + cycles - 1

	cpu.PC += instruction.Bytes
	instruction.Exec(cpu, context)
	cpu.Cycles += cycles
}

// Reset starts the CPU the way the console does at power on: it loads the
// program counter from the reset vector at $FFFC-$FFFD. The reset sequence
// takes 7 cycles.
// See: https://www.nesdev.org/wiki/CPU_power_up_state
func (cpu *CPU) Reset() {
	cpu.PC = cpu.read16(0xFFFC)
	cpu.SP = 0xFD
	cpu.byteToFlags(0x24)
	cpu.Cycles = 7
}

// NMI handles a non-maskable interrupt, which the PPU sends at the start of
// vblank. It jumps through the vector at $FFFA-$FFFB.
func (cpu *CPU) NMI() {
	cpu.interrupt(0xFFFA)
}

// IRQ handles a maskable interrupt, from the APU or a mapper. It jumps
// through the vector at $FFFE-$FFFF. The caller checks the I flag, since
// the IRQ line stays asserted until the interrupt is acknowledged.
func (cpu *CPU) IRQ() {
	cpu.interrupt(0xFFFE)
}

// Like BRK, interrupts push the PC and status flags, but with the B flag
// clear.
// See: https://www.nesdev.org/wiki/CPU_interrupts
func (cpu *CPU) interrupt(vector uint16) {
	cpu.stackPush16(cpu.PC)
	cpu.stackPush(cpu.flagsToByte()&^0x10 | 0x20)
	cpu.IFlag = true
	cpu.PC = cpu.read16(vector)
	cpu.Cycles += 7
}

func (cpu *CPU) read16(address uint16) uint16 {
	lo := uint16(cpu.Memory.Read(address))
	hi := uint16(cpu.Memory.Read(address + 1))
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
	cpu.Memory.Write(0x100|uint16(cpu.SP), value)
	cpu.SP -= 1
}

func (cpu *CPU) stackPop() byte {
	cpu.SP += 1
	return cpu.Memory.Read(0x100 | uint16(cpu.SP))
}

// modify applies a read-modify-write operation to the instruction's
// operand, which is either the accumulator or a location in memory.
func (cpu *CPU) modify(context *InstructionContext, operation func(byte) byte) {
	if context.AddressingMode == Accumulator {
		cpu.A = operation(cpu.A)
	} else {
		cpu.Memory.Write(context.Address, operation(cpu.Memory.Read(context.Address)))
	}
}

func context(cpu *CPU, opcode byte) *InstructionContext {
	var address uint16
	var pageCrossed = false
	var mode = instructionMap[opcode].AddressingMode

	switch mode {
	case Immediate:
		address = cpu.PC + 1
	case Accumulator:
	case ZeroPage:
		address = uint16(cpu.Memory.Read(cpu.PC+1)) & 0x00FF
	case ZeroPageX:
		address = uint16(cpu.Memory.Read(cpu.PC+1)+cpu.X) & 0x00FF
	case ZeroPageY:
		address = uint16(cpu.Memory.Read(cpu.PC+1)+cpu.Y) & 0x00FF
	case Absolute:
		address = uint16(cpu.Memory.Read(cpu.PC+2))<<8 | uint16(cpu.Memory.Read(cpu.PC+1))
	case AbsoluteX:
		address = (uint16(cpu.Memory.Read(cpu.PC+2))<<8 | uint16(cpu.Memory.Read(cpu.PC+1))) + uint16(cpu.X)
		if (address & 0x00FF) < uint16(cpu.X) {
			pageCrossed = true
		}
	case AbsoluteY:
		address = (uint16(cpu.Memory.Read(cpu.PC+2))<<8 | uint16(cpu.Memory.Read(cpu.PC+1))) + uint16(cpu.Y)
		if (address & 0x00FF) < uint16(cpu.Y) {
			pageCrossed = true
		}
	case IndexedIndirect:
		intermediateAddress := (uint8(cpu.Memory.Read(cpu.PC+1)) + cpu.X)
		lo := cpu.Memory.Read(uint16(intermediateAddress))
		hi := cpu.Memory.Read(uint16(intermediateAddress + 1))
		address = uint16(hi)<<8 | uint16(lo)
	case IndirectIndexed:
		zeroPageAddress := cpu.Memory.Read(cpu.PC + 1)
		lo := cpu.Memory.Read(uint16(zeroPageAddress))
		hi := cpu.Memory.Read(uint16(zeroPageAddress + 1))
		intermediateAddress := uint16(hi)<<8 | uint16(lo)
		address = intermediateAddress + uint16(cpu.Y)

		if (address & 0x00FF) < uint16(cpu.Y) {
			pageCrossed = true
		}
	case Relative:
		address = cpu.PC + 1
	case Indirect:
		// NOTE: This addressing mode implements a hardware bug.
		// The operand of the instruction is an intermediate address.
		// This intermediate address contains the low byte of the JMP target address.
		// The high byte of the JMP target address is stored in the following address
		// (intermediate address + 1). However If the intermediate address falls on a
		// memory page boundary (i.e. the first byte is on $xxFF, where xx is any number),
		// it does not correctly look at the next page when reading the high byte of the
		// JMP target address. A concrete example: If the instruction has the operand $10FF,
		// it will read the LSB of the JMP address from $10FF, but will read the MSB of the JMP
		// address from $1000 instead of $1100.
		intermediateLo := uint16(cpu.Memory.Read(cpu.PC+2))<<8 | uint16(cpu.Memory.Read(cpu.PC+1))
		intermediateHi := (intermediateLo & 0xFF00) | ((intermediateLo + 1) & 0x00FF) // this is the bug
		address = uint16(cpu.Memory.Read(intermediateHi))<<8 | uint16(cpu.Memory.Read(intermediateLo))
	case Implied:
	}

	return &InstructionContext{
		PageCrossed:    pageCrossed,
		Address:        address,
		AddressingMode: mode,
	}
}

func NewCPU(memory Memory) *CPU {
	return &CPU{
		Memory: memory,
		PC:     0x00,
		SP:     0xFD,
		A:      0x00,
		X:      0x00,
		Y:      0x00,
		Cycles: 0,
	}
}
