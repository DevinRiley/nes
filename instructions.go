package nes

type AddressingMode uint8

const (
	_               AddressingMode = iota
	Absolute                       // 1
	AbsoluteX                      // 2
	AbsoluteY                      // 3
	Accumulator                    // 4
	Immediate                      // 5
	Implied                        // 6
	IndexedIndirect                // 7
	Indirect                       // 8
	IndirectIndexed                // 9
	Relative                       // 10
	ZeroPage                       // 11
	ZeroPageX                      // 12
	ZeroPageY                      // 13
)

// Instruction describes an opcode. The CPU works out how long an
// instruction takes from the bus accesses it makes, so Cycles isn't used
// to run it; a test checks every instruction takes as long as it says.
// AddCycleOnPageCross is used: it marks the instructions that only make
// the extra read for indexed addressing when the index crosses a page.
type Instruction struct {
	Bytes               uint16
	Cycles              uint
	AddCycleOnPageCross bool
	AddressingMode      AddressingMode
	Assembly            string
	Opcode              byte
	Exec                func(*CPU, *InstructionContext)
}

type InstructionContext struct {
	Address        uint16
	AddressingMode AddressingMode
}

// instructions holds every implemented opcode's instruction, indexed by
// opcode. The opcodes that aren't implemented, which jam the CPU on real
// hardware, are left empty, with a nil Exec.
var instructions = [256]Instruction{
	0x00: Instruction{
		Bytes:               2,
		Cycles:              7,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "BRK",
		Opcode:              0x00,
		Exec:                BRK,
	},
	0x01: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      IndexedIndirect,
		Assembly:            "ORA",
		Opcode:              0x01,
		Exec:                ORA,
	},
	0x03: Instruction{
		Bytes:               2,
		Cycles:              8,
		AddCycleOnPageCross: false,
		AddressingMode:      IndexedIndirect,
		Assembly:            "*SLO",
		Opcode:              0x03,
		Exec:                SLO,
	},
	0x04: Instruction{
		Bytes:               2,
		Cycles:              3,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "*NOP",
		Opcode:              0x04,
		Exec:                NOP,
	},
	0x05: Instruction{
		Bytes:               2,
		Cycles:              3,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "ORA",
		Opcode:              0x05,
		Exec:                ORA,
	},
	0x06: Instruction{
		Bytes:               2,
		Cycles:              5,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "ASL",
		Opcode:              0x06,
		Exec:                ASL,
	},
	0x07: Instruction{
		Bytes:               2,
		Cycles:              5,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "*SLO",
		Opcode:              0x07,
		Exec:                SLO,
	},
	0x08: Instruction{
		Bytes:               1,
		Cycles:              3,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "PHP",
		Opcode:              0x08,
		Exec:                PHP,
	},
	0x09: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "ORA",
		Opcode:              0x09,
		Exec:                ORA,
	},
	0x0A: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Accumulator,
		Assembly:            "ASL",
		Opcode:              0x0A,
		Exec:                ASL,
	},
	0x0B: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "*ANC",
		Opcode:              0x0B,
		Exec:                ANC,
	},
	0x0C: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "*NOP",
		Opcode:              0x0C,
		Exec:                NOP,
	},
	0x0D: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "ORA",
		Opcode:              0x0D,
		Exec:                ORA,
	},
	0x0E: Instruction{
		Bytes:               3,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "ASL",
		Opcode:              0x0E,
		Exec:                ASL,
	},
	0x0F: Instruction{
		Bytes:               3,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "*SLO",
		Opcode:              0x0F,
		Exec:                SLO,
	},
	0x10: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Relative,
		Assembly:            "BPL",
		Opcode:              0x10,
		Exec:                BPL,
	},
	0x11: Instruction{
		Bytes:               2,
		Cycles:              5,
		AddCycleOnPageCross: true,
		AddressingMode:      IndirectIndexed,
		Assembly:            "ORA",
		Opcode:              0x11,
		Exec:                ORA,
	},
	0x13: Instruction{
		Bytes:               2,
		Cycles:              8,
		AddCycleOnPageCross: false,
		AddressingMode:      IndirectIndexed,
		Assembly:            "*SLO",
		Opcode:              0x13,
		Exec:                SLO,
	},
	0x14: Instruction{
		Bytes:               2,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "*NOP",
		Opcode:              0x14,
		Exec:                NOP,
	},
	0x15: Instruction{
		Bytes:               2,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "ORA",
		Opcode:              0x15,
		Exec:                ORA,
	},
	0x16: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "ASL",
		Opcode:              0x16,
		Exec:                ASL,
	},
	0x17: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "*SLO",
		Opcode:              0x17,
		Exec:                SLO,
	},
	0x18: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "CLC",
		Opcode:              0x18,
		Exec:                CLC,
	},
	0x19: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteY,
		Assembly:            "ORA",
		Opcode:              0x19,
		Exec:                ORA,
	},
	0x1A: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "*NOP",
		Opcode:              0x1A,
		Exec:                NOP,
	},
	0x1B: Instruction{
		Bytes:               3,
		Cycles:              7,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteY,
		Assembly:            "*SLO",
		Opcode:              0x1B,
		Exec:                SLO,
	},
	0x1C: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteX,
		Assembly:            "*NOP",
		Opcode:              0x1C,
		Exec:                NOP,
	},
	0x1D: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteX,
		Assembly:            "ORA",
		Opcode:              0x1D,
		Exec:                ORA,
	},
	0x1E: Instruction{
		Bytes:               3,
		Cycles:              7,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteX,
		Assembly:            "ASL",
		Opcode:              0x1E,
		Exec:                ASL,
	},
	0x1F: Instruction{
		Bytes:               3,
		Cycles:              7,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteX,
		Assembly:            "*SLO",
		Opcode:              0x1F,
		Exec:                SLO,
	},
	0x20: Instruction{
		Bytes:               3,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "JSR",
		Opcode:              0x20,
		Exec:                JSR,
	},
	0x21: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      IndexedIndirect,
		Assembly:            "AND",
		Opcode:              0x21,
		Exec:                AND,
	},
	0x23: Instruction{
		Bytes:               2,
		Cycles:              8,
		AddCycleOnPageCross: false,
		AddressingMode:      IndexedIndirect,
		Assembly:            "*RLA",
		Opcode:              0x23,
		Exec:                RLA,
	},
	0x24: Instruction{
		Bytes:               2,
		Cycles:              3,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "BIT",
		Opcode:              0x24,
		Exec:                BIT,
	},
	0x25: Instruction{
		Bytes:               2,
		Cycles:              3,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "AND",
		Opcode:              0x25,
		Exec:                AND,
	},
	0x26: Instruction{
		Bytes:               2,
		Cycles:              5,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "ROL",
		Opcode:              0x26,
		Exec:                ROL,
	},
	0x27: Instruction{
		Bytes:               2,
		Cycles:              5,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "*RLA",
		Opcode:              0x27,
		Exec:                RLA,
	},
	0x28: Instruction{
		Bytes:               1,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "PLP",
		Opcode:              0x28,
		Exec:                PLP,
	},
	0x29: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "AND",
		Opcode:              0x29,
		Exec:                AND,
	},
	0x2A: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Accumulator,
		Assembly:            "ROL",
		Opcode:              0x2A,
		Exec:                ROL,
	},
	0x2B: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "*ANC",
		Opcode:              0x2B,
		Exec:                ANC,
	},
	0x2C: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "BIT",
		Opcode:              0x2C,
		Exec:                BIT,
	},
	0x2D: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "AND",
		Opcode:              0x2D,
		Exec:                AND,
	},
	0x2E: Instruction{
		Bytes:               3,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "ROL",
		Opcode:              0x2E,
		Exec:                ROL,
	},
	0x2F: Instruction{
		Bytes:               3,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "*RLA",
		Opcode:              0x2F,
		Exec:                RLA,
	},
	0x30: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Relative,
		Assembly:            "BMI",
		Opcode:              0x30,
		Exec:                BMI,
	},
	0x31: Instruction{
		Bytes:               2,
		Cycles:              5,
		AddCycleOnPageCross: true,
		AddressingMode:      IndirectIndexed,
		Assembly:            "AND",
		Opcode:              0x31,
		Exec:                AND,
	},
	0x33: Instruction{
		Bytes:               2,
		Cycles:              8,
		AddCycleOnPageCross: false,
		AddressingMode:      IndirectIndexed,
		Assembly:            "*RLA",
		Opcode:              0x33,
		Exec:                RLA,
	},
	0x34: Instruction{
		Bytes:               2,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "*NOP",
		Opcode:              0x34,
		Exec:                NOP,
	},
	0x35: Instruction{
		Bytes:               2,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "AND",
		Opcode:              0x35,
		Exec:                AND,
	},
	0x36: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "ROL",
		Opcode:              0x36,
		Exec:                ROL,
	},
	0x37: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "*RLA",
		Opcode:              0x37,
		Exec:                RLA,
	},
	0x38: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "SEC",
		Opcode:              0x38,
		Exec:                SEC,
	},
	0x39: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteY,
		Assembly:            "AND",
		Opcode:              0x39,
		Exec:                AND,
	},
	0x3A: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "*NOP",
		Opcode:              0x3A,
		Exec:                NOP,
	},
	0x3B: Instruction{
		Bytes:               3,
		Cycles:              7,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteY,
		Assembly:            "*RLA",
		Opcode:              0x3B,
		Exec:                RLA,
	},
	0x3C: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteX,
		Assembly:            "*NOP",
		Opcode:              0x3C,
		Exec:                NOP,
	},
	0x3D: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteX,
		Assembly:            "AND",
		Opcode:              0x3D,
		Exec:                AND,
	},
	0x3E: Instruction{
		Bytes:               3,
		Cycles:              7,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteX,
		Assembly:            "ROL",
		Opcode:              0x3E,
		Exec:                ROL,
	},
	0x3F: Instruction{
		Bytes:               3,
		Cycles:              7,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteX,
		Assembly:            "*RLA",
		Opcode:              0x3F,
		Exec:                RLA,
	},
	0x40: Instruction{
		Bytes:               1,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "RTI",
		Opcode:              0x40,
		Exec:                RTI,
	},
	0x41: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      IndexedIndirect,
		Assembly:            "EOR",
		Opcode:              0x41,
		Exec:                EOR,
	},
	0x43: Instruction{
		Bytes:               2,
		Cycles:              8,
		AddCycleOnPageCross: false,
		AddressingMode:      IndexedIndirect,
		Assembly:            "*SRE",
		Opcode:              0x43,
		Exec:                SRE,
	},
	0x44: Instruction{
		Bytes:               2,
		Cycles:              3,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "*NOP",
		Opcode:              0x44,
		Exec:                NOP,
	},
	0x45: Instruction{
		Bytes:               2,
		Cycles:              3,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "EOR",
		Opcode:              0x45,
		Exec:                EOR,
	},
	0x46: Instruction{
		Bytes:               2,
		Cycles:              5,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "LSR",
		Opcode:              0x46,
		Exec:                LSR,
	},
	0x47: Instruction{
		Bytes:               2,
		Cycles:              5,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "*SRE",
		Opcode:              0x47,
		Exec:                SRE,
	},
	0x48: Instruction{
		Bytes:               1,
		Cycles:              3,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "PHA",
		Opcode:              0x48,
		Exec:                PHA,
	},
	0x49: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "EOR",
		Opcode:              0x49,
		Exec:                EOR,
	},
	0x4A: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Accumulator,
		Assembly:            "LSR",
		Opcode:              0x4A,
		Exec:                LSR,
	},
	0x4B: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "*ALR",
		Opcode:              0x4B,
		Exec:                ALR,
	},
	0x4C: Instruction{
		Bytes:               3,
		Cycles:              3,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "JMP",
		Opcode:              0x4C,
		Exec:                JMP,
	},
	0x4D: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "EOR",
		Opcode:              0x4D,
		Exec:                EOR,
	},
	0x4E: Instruction{
		Bytes:               3,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "LSR",
		Opcode:              0x4E,
		Exec:                LSR,
	},
	0x4F: Instruction{
		Bytes:               3,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "*SRE",
		Opcode:              0x4F,
		Exec:                SRE,
	},
	0x50: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Relative,
		Assembly:            "BVC",
		Opcode:              0x50,
		Exec:                BVC,
	},
	0x51: Instruction{
		Bytes:               2,
		Cycles:              5,
		AddCycleOnPageCross: true,
		AddressingMode:      IndirectIndexed,
		Assembly:            "EOR",
		Opcode:              0x51,
		Exec:                EOR,
	},
	0x53: Instruction{
		Bytes:               2,
		Cycles:              8,
		AddCycleOnPageCross: false,
		AddressingMode:      IndirectIndexed,
		Assembly:            "*SRE",
		Opcode:              0x53,
		Exec:                SRE,
	},
	0x54: Instruction{
		Bytes:               2,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "*NOP",
		Opcode:              0x54,
		Exec:                NOP,
	},
	0x55: Instruction{
		Bytes:               2,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "EOR",
		Opcode:              0x55,
		Exec:                EOR,
	},
	0x56: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "LSR",
		Opcode:              0x56,
		Exec:                LSR,
	},
	0x57: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "*SRE",
		Opcode:              0x57,
		Exec:                SRE,
	},
	0x58: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "CLI",
		Opcode:              0x58,
		Exec:                CLI,
	},
	0x59: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteY,
		Assembly:            "EOR",
		Opcode:              0x59,
		Exec:                EOR,
	},
	0x5A: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "*NOP",
		Opcode:              0x5A,
		Exec:                NOP,
	},
	0x5B: Instruction{
		Bytes:               3,
		Cycles:              7,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteY,
		Assembly:            "*SRE",
		Opcode:              0x5B,
		Exec:                SRE,
	},
	0x5C: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteX,
		Assembly:            "*NOP",
		Opcode:              0x5C,
		Exec:                NOP,
	},
	0x5D: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteX,
		Assembly:            "EOR",
		Opcode:              0x5D,
		Exec:                EOR,
	},
	0x5E: Instruction{
		Bytes:               3,
		Cycles:              7,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteX,
		Assembly:            "LSR",
		Opcode:              0x5E,
		Exec:                LSR,
	},
	0x5F: Instruction{
		Bytes:               3,
		Cycles:              7,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteX,
		Assembly:            "*SRE",
		Opcode:              0x5F,
		Exec:                SRE,
	},
	0x60: Instruction{
		Bytes:               1,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "RTS",
		Opcode:              0x60,
		Exec:                RTS,
	},
	0x61: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      IndexedIndirect,
		Assembly:            "ADC",
		Opcode:              0x61,
		Exec:                ADC,
	},
	0x63: Instruction{
		Bytes:               2,
		Cycles:              8,
		AddCycleOnPageCross: false,
		AddressingMode:      IndexedIndirect,
		Assembly:            "*RRA",
		Opcode:              0x63,
		Exec:                RRA,
	},
	0x64: Instruction{
		Bytes:               2,
		Cycles:              3,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "*NOP",
		Opcode:              0x64,
		Exec:                NOP,
	},
	0x65: Instruction{
		Bytes:               2,
		Cycles:              3,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "ADC",
		Opcode:              0x65,
		Exec:                ADC,
	},
	0x66: Instruction{
		Bytes:               2,
		Cycles:              5,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "ROR",
		Opcode:              0x66,
		Exec:                ROR,
	},
	0x67: Instruction{
		Bytes:               2,
		Cycles:              5,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "*RRA",
		Opcode:              0x67,
		Exec:                RRA,
	},
	0x68: Instruction{
		Bytes:               1,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "PLA",
		Opcode:              0x68,
		Exec:                PLA,
	},
	0x69: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "ADC",
		Opcode:              0x69,
		Exec:                ADC,
	},
	0x6A: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Accumulator,
		Assembly:            "ROR",
		Opcode:              0x6A,
		Exec:                ROR,
	},
	0x6B: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "*ARR",
		Opcode:              0x6B,
		Exec:                ARR,
	},
	0x6C: Instruction{
		Bytes:               3,
		Cycles:              5,
		AddCycleOnPageCross: false,
		AddressingMode:      Indirect,
		Assembly:            "JMP",
		Opcode:              0x6C,
		Exec:                JMP,
	},
	0x6D: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "ADC",
		Opcode:              0x6D,
		Exec:                ADC,
	},
	0x6E: Instruction{
		Bytes:               3,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "ROR",
		Opcode:              0x6E,
		Exec:                ROR,
	},
	0x6F: Instruction{
		Bytes:               3,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "*RRA",
		Opcode:              0x6F,
		Exec:                RRA,
	},
	0x70: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Relative,
		Assembly:            "BVS",
		Opcode:              0x70,
		Exec:                BVS,
	},
	0x71: Instruction{
		Bytes:               2,
		Cycles:              5,
		AddCycleOnPageCross: true,
		AddressingMode:      IndirectIndexed,
		Assembly:            "ADC",
		Opcode:              0x71,
		Exec:                ADC,
	},
	0x73: Instruction{
		Bytes:               2,
		Cycles:              8,
		AddCycleOnPageCross: false,
		AddressingMode:      IndirectIndexed,
		Assembly:            "*RRA",
		Opcode:              0x73,
		Exec:                RRA,
	},
	0x74: Instruction{
		Bytes:               2,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "*NOP",
		Opcode:              0x74,
		Exec:                NOP,
	},
	0x75: Instruction{
		Bytes:               2,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "ADC",
		Opcode:              0x75,
		Exec:                ADC,
	},
	0x76: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "ROR",
		Opcode:              0x76,
		Exec:                ROR,
	},
	0x77: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "*RRA",
		Opcode:              0x77,
		Exec:                RRA,
	},
	0x78: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "SEI",
		Opcode:              0x78,
		Exec:                SEI,
	},
	0x79: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteY,
		Assembly:            "ADC",
		Opcode:              0x79,
		Exec:                ADC,
	},
	0x7A: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "*NOP",
		Opcode:              0x7A,
		Exec:                NOP,
	},
	0x7B: Instruction{
		Bytes:               3,
		Cycles:              7,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteY,
		Assembly:            "*RRA",
		Opcode:              0x7B,
		Exec:                RRA,
	},
	0x7C: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteX,
		Assembly:            "*NOP",
		Opcode:              0x7C,
		Exec:                NOP,
	},
	0x7D: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteX,
		Assembly:            "ADC",
		Opcode:              0x7D,
		Exec:                ADC,
	},
	0x7E: Instruction{
		Bytes:               3,
		Cycles:              7,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteX,
		Assembly:            "ROR",
		Opcode:              0x7E,
		Exec:                ROR,
	},
	0x7F: Instruction{
		Bytes:               3,
		Cycles:              7,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteX,
		Assembly:            "*RRA",
		Opcode:              0x7F,
		Exec:                RRA,
	},
	0x80: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "*NOP",
		Opcode:              0x80,
		Exec:                NOP,
	},
	0x81: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      IndexedIndirect,
		Assembly:            "STA",
		Opcode:              0x81,
		Exec:                STA,
	},
	0x82: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "*NOP",
		Opcode:              0x82,
		Exec:                NOP,
	},
	0x83: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      IndexedIndirect,
		Assembly:            "*SAX",
		Opcode:              0x83,
		Exec:                SAX,
	},
	0x84: Instruction{
		Bytes:               2,
		Cycles:              3,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "STY",
		Opcode:              0x84,
		Exec:                STY,
	},
	0x85: Instruction{
		Bytes:               2,
		Cycles:              3,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "STA",
		Opcode:              0x85,
		Exec:                STA,
	},
	0x86: Instruction{
		Bytes:               2,
		Cycles:              3,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "STX",
		Opcode:              0x86,
		Exec:                STX,
	},
	0x87: Instruction{
		Bytes:               2,
		Cycles:              3,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "*SAX",
		Opcode:              0x87,
		Exec:                SAX,
	},
	0x88: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "DEY",
		Opcode:              0x88,
		Exec:                DEY,
	},
	0x89: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "*NOP",
		Opcode:              0x89,
		Exec:                NOP,
	},
	0x8A: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "TXA",
		Opcode:              0x8A,
		Exec:                TXA,
	},
	0x8B: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "*XAA",
		Opcode:              0x8B,
		Exec:                XAA,
	},
	0x8C: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "STY",
		Opcode:              0x8C,
		Exec:                STY,
	},
	0x8D: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "STA",
		Opcode:              0x8D,
		Exec:                STA,
	},
	0x8E: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "STX",
		Opcode:              0x8E,
		Exec:                STX,
	},
	0x8F: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "*SAX",
		Opcode:              0x8F,
		Exec:                SAX,
	},
	0x90: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Relative,
		Assembly:            "BCC",
		Opcode:              0x90,
		Exec:                BCC,
	},
	0x91: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      IndirectIndexed,
		Assembly:            "STA",
		Opcode:              0x91,
		Exec:                STA,
	},
	0x93: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      IndirectIndexed,
		Assembly:            "*AHX",
		Opcode:              0x93,
		Exec:                AHX,
	},
	0x94: Instruction{
		Bytes:               2,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "STY",
		Opcode:              0x94,
		Exec:                STY,
	},
	0x95: Instruction{
		Bytes:               2,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "STA",
		Opcode:              0x95,
		Exec:                STA,
	},
	0x96: Instruction{
		Bytes:               2,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageY,
		Assembly:            "STA",
		Opcode:              0x96,
		Exec:                STX,
	},
	0x97: Instruction{
		Bytes:               2,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageY,
		Assembly:            "*SAX",
		Opcode:              0x97,
		Exec:                SAX,
	},
	0x98: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "TYA",
		Opcode:              0x98,
		Exec:                TYA,
	},
	0x99: Instruction{
		Bytes:               3,
		Cycles:              5,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteY,
		Assembly:            "STA",
		Opcode:              0x99,
		Exec:                STA,
	},
	0x9A: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "TXS",
		Opcode:              0x9A,
		Exec:                TXS,
	},
	0x9B: Instruction{
		Bytes:               3,
		Cycles:              5,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteY,
		Assembly:            "*TAS",
		Opcode:              0x9B,
		Exec:                TAS,
	},
	0x9C: Instruction{
		Bytes:               3,
		Cycles:              5,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteX,
		Assembly:            "*SHY",
		Opcode:              0x9C,
		Exec:                SHY,
	},
	0x9D: Instruction{
		Bytes:               3,
		Cycles:              5,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteX,
		Assembly:            "STA",
		Opcode:              0x9D,
		Exec:                STA,
	},
	0x9E: Instruction{
		Bytes:               3,
		Cycles:              5,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteY,
		Assembly:            "*SHX",
		Opcode:              0x9E,
		Exec:                SHX,
	},
	0x9F: Instruction{
		Bytes:               3,
		Cycles:              5,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteY,
		Assembly:            "*AHX",
		Opcode:              0x9F,
		Exec:                AHX,
	},
	0xA0: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "LDY",
		Opcode:              0xA0,
		Exec:                LDY,
	},
	0xA1: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      IndexedIndirect,
		Assembly:            "LDA",
		Opcode:              0xA1,
		Exec:                LDA,
	},
	0xA2: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "LDX",
		Opcode:              0xA2,
		Exec:                LDX,
	},
	0xA3: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      IndexedIndirect,
		Assembly:            "*LAX",
		Opcode:              0xA3,
		Exec:                LAX,
	},
	0xA4: Instruction{
		Bytes:               2,
		Cycles:              3,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "LDY",
		Opcode:              0xA4,
		Exec:                LDY,
	},
	0xA5: Instruction{
		Bytes:               2,
		Cycles:              3,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "LDA",
		Opcode:              0xA5,
		Exec:                LDA,
	},
	0xA6: Instruction{
		Bytes:               2,
		Cycles:              3,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "LDX",
		Opcode:              0xA6,
		Exec:                LDX,
	},
	0xA7: Instruction{
		Bytes:               2,
		Cycles:              3,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "*LAX",
		Opcode:              0xA7,
		Exec:                LAX,
	},
	0xA8: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "TAY",
		Opcode:              0xA8,
		Exec:                TAY,
	},
	0xA9: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "LDA",
		Opcode:              0xA9,
		Exec:                LDA,
	},
	0xAA: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "TAX",
		Opcode:              0xAA,
		Exec:                TAX,
	},
	0xAB: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "*LXA",
		Opcode:              0xAB,
		Exec:                LXA,
	},
	0xAC: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "LDY",
		Opcode:              0xAC,
		Exec:                LDY,
	},
	0xAD: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "LDA",
		Opcode:              0xAD,
		Exec:                LDA,
	},
	0xAE: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "LDX",
		Opcode:              0xAE,
		Exec:                LDX,
	},
	0xAF: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "*LAX",
		Opcode:              0xAF,
		Exec:                LAX,
	},
	0xB0: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Relative,
		Assembly:            "BCS",
		Opcode:              0xB0,
		Exec:                BCS,
	},
	0xB1: Instruction{
		Bytes:               2,
		Cycles:              5,
		AddCycleOnPageCross: true,
		AddressingMode:      IndirectIndexed,
		Assembly:            "LDA",
		Opcode:              0xB1,
		Exec:                LDA,
	},
	0xB3: Instruction{
		Bytes:               2,
		Cycles:              5,
		AddCycleOnPageCross: true,
		AddressingMode:      IndirectIndexed,
		Assembly:            "*LAX",
		Opcode:              0xB3,
		Exec:                LAX,
	},
	0xB4: Instruction{
		Bytes:               2,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "LDY",
		Opcode:              0xB4,
		Exec:                LDY,
	},
	0xB5: Instruction{
		Bytes:               2,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "LDA",
		Opcode:              0xB5,
		Exec:                LDA,
	},
	0xB6: Instruction{
		Bytes:               2,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageY,
		Assembly:            "LDX",
		Opcode:              0xB6,
		Exec:                LDX,
	},
	0xB7: Instruction{
		Bytes:               2,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageY,
		Assembly:            "*LAX",
		Opcode:              0xB7,
		Exec:                LAX,
	},
	0xB8: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "CLV",
		Opcode:              0xB8,
		Exec:                CLV,
	},
	0xB9: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteY,
		Assembly:            "LDA",
		Opcode:              0xB9,
		Exec:                LDA,
	},
	0xBA: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "TSX",
		Opcode:              0xBA,
		Exec:                TSX,
	},
	0xBB: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteY,
		Assembly:            "*LAS",
		Opcode:              0xBB,
		Exec:                LAS,
	},
	0xBC: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteX,
		Assembly:            "LDY",
		Opcode:              0xBC,
		Exec:                LDY,
	},
	0xBD: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteX,
		Assembly:            "LDA",
		Opcode:              0xBD,
		Exec:                LDA,
	},
	0xBE: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteY,
		Assembly:            "LDX",
		Opcode:              0xBE,
		Exec:                LDX,
	},
	0xBF: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteY,
		Assembly:            "*LAX",
		Opcode:              0xBF,
		Exec:                LAX,
	},
	0xC0: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "CPY",
		Opcode:              0xC0,
		Exec:                CPY,
	},
	0xC1: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      IndexedIndirect,
		Assembly:            "CMP",
		Opcode:              0xC1,
		Exec:                CMP,
	},
	0xC2: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "*NOP",
		Opcode:              0xC2,
		Exec:                NOP,
	},
	0xC3: Instruction{
		Bytes:               2,
		Cycles:              8,
		AddCycleOnPageCross: false,
		AddressingMode:      IndexedIndirect,
		Assembly:            "*DCP",
		Opcode:              0xC3,
		Exec:                DCP,
	},
	0xC4: Instruction{
		Bytes:               2,
		Cycles:              3,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "CPY",
		Opcode:              0xC4,
		Exec:                CPY,
	},
	0xC5: Instruction{
		Bytes:               2,
		Cycles:              3,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "CMP",
		Opcode:              0xC5,
		Exec:                CMP,
	},
	0xC6: Instruction{
		Bytes:               2,
		Cycles:              5,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "DEC",
		Opcode:              0xC6,
		Exec:                DEC,
	},
	0xC7: Instruction{
		Bytes:               2,
		Cycles:              5,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "*DCP",
		Opcode:              0xC7,
		Exec:                DCP,
	},
	0xC8: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "INY",
		Opcode:              0xC8,
		Exec:                INY,
	},
	0xC9: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "CMP",
		Opcode:              0xC9,
		Exec:                CMP,
	},
	0xCA: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "DEX",
		Opcode:              0xCA,
		Exec:                DEX,
	},
	0xCB: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "*AXS",
		Opcode:              0xCB,
		Exec:                AXS,
	},
	0xCC: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "CPY",
		Opcode:              0xCC,
		Exec:                CPY,
	},
	0xCD: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "CMP",
		Opcode:              0xCD,
		Exec:                CMP,
	},
	0xCE: Instruction{
		Bytes:               3,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "DEC",
		Opcode:              0xCE,
		Exec:                DEC,
	},
	0xCF: Instruction{
		Bytes:               3,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "*DCP",
		Opcode:              0xCF,
		Exec:                DCP,
	},
	0xD0: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Relative,
		Assembly:            "BNE",
		Opcode:              0xD0,
		Exec:                BNE,
	},
	0xD1: Instruction{
		Bytes:               2,
		Cycles:              5,
		AddCycleOnPageCross: true,
		AddressingMode:      IndirectIndexed,
		Assembly:            "CMP",
		Opcode:              0xD1,
		Exec:                CMP,
	},
	0xD3: Instruction{
		Bytes:               2,
		Cycles:              8,
		AddCycleOnPageCross: false,
		AddressingMode:      IndirectIndexed,
		Assembly:            "*DCP",
		Opcode:              0xD3,
		Exec:                DCP,
	},
	0xD4: Instruction{
		Bytes:               2,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "*NOP",
		Opcode:              0xD4,
		Exec:                NOP,
	},
	0xD5: Instruction{
		Bytes:               2,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "CMP",
		Opcode:              0xD5,
		Exec:                CMP,
	},
	0xD6: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "DEC",
		Opcode:              0xD6,
		Exec:                DEC,
	},
	0xD7: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "*DCP",
		Opcode:              0xD7,
		Exec:                DCP,
	},
	0xD8: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "CLD",
		Opcode:              0xD8,
		Exec:                CLD,
	},
	0xD9: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteY,
		Assembly:            "CMP",
		Opcode:              0xD9,
		Exec:                CMP,
	},
	0xDA: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "*NOP",
		Opcode:              0xDA,
		Exec:                NOP,
	},
	0xDB: Instruction{
		Bytes:               3,
		Cycles:              7,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteY,
		Assembly:            "*DCP",
		Opcode:              0xDB,
		Exec:                DCP,
	},
	0xDC: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteX,
		Assembly:            "*NOP",
		Opcode:              0xDC,
		Exec:                NOP,
	},
	0xDD: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteX,
		Assembly:            "CMP",
		Opcode:              0xDD,
		Exec:                CMP,
	},
	0xDE: Instruction{
		Bytes:               3,
		Cycles:              7,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteX,
		Assembly:            "DEC",
		Opcode:              0xDE,
		Exec:                DEC,
	},
	0xDF: Instruction{
		Bytes:               3,
		Cycles:              7,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteX,
		Assembly:            "*DCP",
		Opcode:              0xDF,
		Exec:                DCP,
	},
	0xE0: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "CPX",
		Opcode:              0xE0,
		Exec:                CPX,
	},
	0xE1: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      IndexedIndirect,
		Assembly:            "SBC",
		Opcode:              0xE1,
		Exec:                SBC,
	},
	0xE2: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "*NOP",
		Opcode:              0xE2,
		Exec:                NOP,
	},
	0xE3: Instruction{
		Bytes:               2,
		Cycles:              8,
		AddCycleOnPageCross: false,
		AddressingMode:      IndexedIndirect,
		Assembly:            "*ISB",
		Opcode:              0xE3,
		Exec:                ISB,
	},
	0xE4: Instruction{
		Bytes:               2,
		Cycles:              3,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "CPX",
		Opcode:              0xE4,
		Exec:                CPX,
	},
	0xE5: Instruction{
		Bytes:               2,
		Cycles:              3,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "SBC",
		Opcode:              0xE5,
		Exec:                SBC,
	},
	0xE6: Instruction{
		Bytes:               2,
		Cycles:              5,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "INC",
		Opcode:              0xE6,
		Exec:                INC,
	},
	0xE7: Instruction{
		Bytes:               2,
		Cycles:              5,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPage,
		Assembly:            "*ISB",
		Opcode:              0xE7,
		Exec:                ISB,
	},
	0xE8: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "INX",
		Opcode:              0xE8,
		Exec:                INX,
	},
	0xE9: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "SBC",
		Opcode:              0xE9,
		Exec:                SBC,
	},
	0xEA: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "NOP",
		Opcode:              0xEA,
		Exec:                NOP,
	},
	0xEB: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Immediate,
		Assembly:            "*SBC",
		Opcode:              0xEB,
		Exec:                SBC,
	},
	0xEC: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "CPX",
		Opcode:              0xEC,
		Exec:                CPX,
	},
	0xED: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "SBC",
		Opcode:              0xED,
		Exec:                SBC,
	},
	0xEE: Instruction{
		Bytes:               3,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "INC",
		Opcode:              0xEE,
		Exec:                INC,
	},
	0xEF: Instruction{
		Bytes:               3,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      Absolute,
		Assembly:            "*ISB",
		Opcode:              0xEF,
		Exec:                ISB,
	},
	0xF0: Instruction{
		Bytes:               2,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Relative,
		Assembly:            "BEQ",
		Opcode:              0xF0,
		Exec:                BEQ,
	},
	0xF1: Instruction{
		Bytes:               2,
		Cycles:              5,
		AddCycleOnPageCross: true,
		AddressingMode:      IndirectIndexed,
		Assembly:            "SBC",
		Opcode:              0xF1,
		Exec:                SBC,
	},
	0xF3: Instruction{
		Bytes:               2,
		Cycles:              8,
		AddCycleOnPageCross: false,
		AddressingMode:      IndirectIndexed,
		Assembly:            "*ISB",
		Opcode:              0xF3,
		Exec:                ISB,
	},
	0xF4: Instruction{
		Bytes:               2,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "*NOP",
		Opcode:              0xF4,
		Exec:                NOP,
	},
	0xF5: Instruction{
		Bytes:               2,
		Cycles:              4,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "SBC",
		Opcode:              0xF5,
		Exec:                SBC,
	},
	0xF6: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "INC",
		Opcode:              0xF6,
		Exec:                INC,
	},
	0xF7: Instruction{
		Bytes:               2,
		Cycles:              6,
		AddCycleOnPageCross: false,
		AddressingMode:      ZeroPageX,
		Assembly:            "*ISB",
		Opcode:              0xF7,
		Exec:                ISB,
	},
	0xF8: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "SED",
		Opcode:              0xF8,
		Exec:                SED,
	},
	0xF9: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteY,
		Assembly:            "SBC",
		Opcode:              0xF9,
		Exec:                SBC,
	},
	0xFA: Instruction{
		Bytes:               1,
		Cycles:              2,
		AddCycleOnPageCross: false,
		AddressingMode:      Implied,
		Assembly:            "*NOP",
		Opcode:              0xFA,
		Exec:                NOP,
	},
	0xFB: Instruction{
		Bytes:               3,
		Cycles:              7,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteY,
		Assembly:            "*ISB",
		Opcode:              0xFB,
		Exec:                ISB,
	},
	0xFC: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteX,
		Assembly:            "*NOP",
		Opcode:              0xFC,
		Exec:                NOP,
	},
	0xFD: Instruction{
		Bytes:               3,
		Cycles:              4,
		AddCycleOnPageCross: true,
		AddressingMode:      AbsoluteX,
		Assembly:            "SBC",
		Opcode:              0xFD,
		Exec:                SBC,
	},
	0xFE: Instruction{
		Bytes:               3,
		Cycles:              7,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteX,
		Assembly:            "INC",
		Opcode:              0xFE,
		Exec:                INC,
	},
	0xFF: Instruction{
		Bytes:               3,
		Cycles:              7,
		AddCycleOnPageCross: false,
		AddressingMode:      AbsoluteX,
		Assembly:            "*ISB",
		Opcode:              0xFF,
		Exec:                ISB,
	},
}

// This function is used interally by the ADC and SBC instructions
var add = func(cpu *CPU, operand byte) {
	accumulator := cpu.A
	carry := cpu.flagToInt(cpu.CFlag)

	sum := uint16(accumulator) + uint16(operand) + uint16(carry)
	cpu.A = byte(sum)

	cpu.CFlag = sum > 0xFF

	// Formula for setting the overflow flag taken from:
	// http://www.righto.com/2012/12/the-6502-overflow-flag-explained.html
	cpu.VFlag = ((accumulator ^ cpu.A) & (operand ^ cpu.A) & 0x80) != 0

	cpu.setZeroAndNegativeFlags(cpu.A)
}

// Subtraction is the same as addition of the one's complement. Here we
// flip the bits of the operand (i.e. take the one's complement) and then
// run the same logic as the ADC instruction
var subtract = func(cpu *CPU, operand byte) {
	add(cpu, ^operand)
}

var AND = func(cpu *CPU, context *InstructionContext) {
	cpu.A = (cpu.A & cpu.read(context.Address))
	cpu.setZeroAndNegativeFlags(cpu.A)
}

var ADC = func(cpu *CPU, context *InstructionContext) {
	add(cpu, cpu.read(context.Address))
}

var ASL = func(cpu *CPU, context *InstructionContext) {
	cpu.modify(context, func(operand byte) byte { return shiftLeft(cpu, operand) })
}

var BCC = func(cpu *CPU, context *InstructionContext) {
	branch(cpu, context, !cpu.CFlag)
}

var BCS = func(cpu *CPU, context *InstructionContext) {
	branch(cpu, context, cpu.CFlag)
}

var BEQ = func(cpu *CPU, context *InstructionContext) {
	branch(cpu, context, cpu.ZFlag)
}

var BIT = func(cpu *CPU, context *InstructionContext) {
	operand := cpu.read(context.Address)
	if (cpu.A & operand) == 0 {
		cpu.ZFlag = true
	} else {
		cpu.ZFlag = false
	}

	cpu.NFlag = cpu.intToFlag(operand & 0x80)
	cpu.VFlag = cpu.intToFlag(operand & 0x40)
}

var BMI = func(cpu *CPU, context *InstructionContext) {
	branch(cpu, context, cpu.NFlag)
}

var BNE = func(cpu *CPU, context *InstructionContext) {
	branch(cpu, context, !cpu.ZFlag)
}

var BPL = func(cpu *CPU, context *InstructionContext) {
	branch(cpu, context, !cpu.NFlag)
}

var BRK = func(cpu *CPU, context *InstructionContext) {
	// BRK is 2 bytes, the second is padding that the addressing cycle read
	cpu.PC++
	cpu.stackPush16(cpu.PC)
	vector := cpu.interruptVector(0xFFFE)
	// push the status flags onto the stack
	// Bits 5 and 4 are always set
	// See: https://wiki.nesdev.com/w/index.php/Status_flags#The_B_flag
	cpu.stackPush(cpu.flagsToByte() | 0x30)
	// Set disable interupt flag
	cpu.IFlag = true
	cpu.PC = cpu.readVector(vector)
	// the first instruction of the handler always runs before an NMI
	cpu.prevNeedNMI = false
}

var BVC = func(cpu *CPU, context *InstructionContext) {
	branch(cpu, context, !cpu.VFlag)
}

var BVS = func(cpu *CPU, context *InstructionContext) {
	branch(cpu, context, cpu.VFlag)
}

var CLC = func(cpu *CPU, context *InstructionContext) {
	cpu.CFlag = false
}

var CLD = func(cpu *CPU, context *InstructionContext) {
	cpu.DFlag = false
}

var CLI = func(cpu *CPU, context *InstructionContext) {
	cpu.IFlag = false
}

var CLV = func(cpu *CPU, context *InstructionContext) {
	cpu.VFlag = false
}

var CMP = func(cpu *CPU, context *InstructionContext) {
	compare(cpu, cpu.A, cpu.read(context.Address))
}

var CPX = func(cpu *CPU, context *InstructionContext) {
	compare(cpu, cpu.X, cpu.read(context.Address))
}

var CPY = func(cpu *CPU, context *InstructionContext) {
	compare(cpu, cpu.Y, cpu.read(context.Address))
}

var DEC = func(cpu *CPU, context *InstructionContext) {
	cpu.modify(context, func(operand byte) byte { return decrement(cpu, operand) })
}

var DEX = func(cpu *CPU, context *InstructionContext) {
	cpu.X = decrement(cpu, cpu.X)
}

var DEY = func(cpu *CPU, context *InstructionContext) {
	cpu.Y = decrement(cpu, cpu.Y)
}

var EOR = func(cpu *CPU, context *InstructionContext) {
	operand := cpu.read(context.Address)
	cpu.A = cpu.A ^ operand
	cpu.setZeroAndNegativeFlags(cpu.A)
}

var INC = func(cpu *CPU, context *InstructionContext) {
	cpu.modify(context, func(operand byte) byte { return increment(cpu, operand) })
}

var INX = func(cpu *CPU, context *InstructionContext) {
	cpu.X = increment(cpu, cpu.X)
}

var INY = func(cpu *CPU, context *InstructionContext) {
	cpu.Y = increment(cpu, cpu.Y)
}

var JMP = func(cpu *CPU, context *InstructionContext) {
	cpu.PC = context.Address
}

// On hardware, JSR pushes the return address before it reads the high
// byte of the target. Here both bytes are read first, which only changes
// the order of a ROM read and two stack writes.
var JSR = func(cpu *CPU, context *InstructionContext) {
	cpu.read(0x100 | uint16(cpu.SP)) // while it holds the low byte
	cpu.stackPush16(cpu.PC - 1)
	cpu.PC = context.Address
}

var LDA = func(cpu *CPU, context *InstructionContext) {
	cpu.A = cpu.read(context.Address)
	cpu.setZeroAndNegativeFlags(cpu.A)
}

var LDX = func(cpu *CPU, context *InstructionContext) {
	cpu.X = cpu.read(context.Address)
	cpu.setZeroAndNegativeFlags(cpu.X)
}

var LDY = func(cpu *CPU, context *InstructionContext) {
	cpu.Y = cpu.read(context.Address)
	cpu.setZeroAndNegativeFlags(cpu.Y)
}

var LSR = func(cpu *CPU, context *InstructionContext) {
	cpu.modify(context, func(operand byte) byte { return shiftRight(cpu, operand) })
}

// NOP reads its operand, if it has one, like any other instruction
var NOP = func(cpu *CPU, context *InstructionContext) {
	if context.AddressingMode != Implied {
		cpu.read(context.Address)
	}
}

var ORA = func(cpu *CPU, context *InstructionContext) {
	cpu.A = cpu.A | cpu.read(context.Address)
	cpu.setZeroAndNegativeFlags(cpu.A)
}

var PHA = func(cpu *CPU, context *InstructionContext) {
	cpu.stackPush(cpu.A)
}

var PHP = func(cpu *CPU, context *InstructionContext) {
	// Bits 5 and 4 are always set according to
	// https://wiki.nesdev.com/w/index.php/Status_flags
	// though the flag status isn't changed
	cpu.stackPush(cpu.flagsToByte() | 0x30)
}

var PLA = func(cpu *CPU, context *InstructionContext) {
	cpu.read(0x100 | uint16(cpu.SP)) // while incrementing SP
	cpu.A = cpu.stackPop()
	cpu.setZeroAndNegativeFlags(cpu.A)
}

var PLP = func(cpu *CPU, context *InstructionContext) {
	cpu.read(0x100 | uint16(cpu.SP)) // while incrementing SP
	cpu.byteToFlags(cpu.stackPop()&0xEF | 0x20)
}

var ROL = func(cpu *CPU, context *InstructionContext) {
	cpu.modify(context, func(operand byte) byte { return rotateLeft(cpu, operand) })
}

var ROR = func(cpu *CPU, context *InstructionContext) {
	cpu.modify(context, func(operand byte) byte { return rotateRight(cpu, operand) })
}

var RTI = func(cpu *CPU, context *InstructionContext) {
	cpu.read(0x100 | uint16(cpu.SP)) // while incrementing SP
	cpu.byteToFlags(cpu.stackPop()&0xEF | 0x20)
	cpu.PC = cpu.stackPop16()
}

var RTS = func(cpu *CPU, context *InstructionContext) {
	cpu.read(0x100 | uint16(cpu.SP)) // while incrementing SP
	cpu.PC = cpu.stackPop16()
	cpu.read(cpu.PC) // while incrementing the PC
	cpu.PC++
}

var SBC = func(cpu *CPU, context *InstructionContext) {
	subtract(cpu, cpu.read(context.Address))
}

var SEC = func(cpu *CPU, context *InstructionContext) {
	cpu.CFlag = true
}

var SED = func(cpu *CPU, context *InstructionContext) {
	cpu.DFlag = true
}

var SEI = func(cpu *CPU, context *InstructionContext) {
	cpu.IFlag = true
}

var STA = func(cpu *CPU, context *InstructionContext) {
	cpu.write(context.Address, cpu.A)
}

var STX = func(cpu *CPU, context *InstructionContext) {
	cpu.write(context.Address, cpu.X)
}

var STY = func(cpu *CPU, context *InstructionContext) {
	cpu.write(context.Address, cpu.Y)
}

var TAX = func(cpu *CPU, context *InstructionContext) {
	cpu.X = cpu.A
	cpu.setZeroAndNegativeFlags(cpu.X)
}

var TAY = func(cpu *CPU, context *InstructionContext) {
	cpu.Y = cpu.A
	cpu.setZeroAndNegativeFlags(cpu.Y)
}

var TSX = func(cpu *CPU, context *InstructionContext) {
	cpu.X = cpu.SP
	cpu.setZeroAndNegativeFlags(cpu.X)
}

var TXA = func(cpu *CPU, context *InstructionContext) {
	cpu.A = cpu.X
	cpu.setZeroAndNegativeFlags(cpu.A)
}

var TXS = func(cpu *CPU, context *InstructionContext) {
	cpu.SP = cpu.X
}

var TYA = func(cpu *CPU, context *InstructionContext) {
	cpu.A = cpu.Y
	cpu.setZeroAndNegativeFlags(cpu.A)
}

// Unofficial opcodes. Most of these combine a read-modify-write instruction
// with an ALU instruction on the result.
// See: https://www.nesdev.org/wiki/CPU_unofficial_opcodes

// DCP: DEC then CMP
var DCP = func(cpu *CPU, context *InstructionContext) {
	compare(cpu, cpu.A, cpu.modify(context, func(operand byte) byte { return operand - 1 }))
}

// ISB (also called ISC): INC then SBC
var ISB = func(cpu *CPU, context *InstructionContext) {
	subtract(cpu, cpu.modify(context, func(operand byte) byte { return operand + 1 }))
}

// LAX: LDA then TAX
var LAX = func(cpu *CPU, context *InstructionContext) {
	LDA(cpu, context)
	cpu.X = cpu.A
}

// RLA: ROL then AND
var RLA = func(cpu *CPU, context *InstructionContext) {
	cpu.A &= cpu.modify(context, func(operand byte) byte { return rotateLeft(cpu, operand) })
	cpu.setZeroAndNegativeFlags(cpu.A)
}

// RRA: ROR then ADC
var RRA = func(cpu *CPU, context *InstructionContext) {
	add(cpu, cpu.modify(context, func(operand byte) byte { return rotateRight(cpu, operand) }))
}

// SAX: store A AND X, without affecting any flags
var SAX = func(cpu *CPU, context *InstructionContext) {
	cpu.write(context.Address, cpu.A&cpu.X)
}

// SLO: ASL then ORA
var SLO = func(cpu *CPU, context *InstructionContext) {
	cpu.A |= cpu.modify(context, func(operand byte) byte { return shiftLeft(cpu, operand) })
	cpu.setZeroAndNegativeFlags(cpu.A)
}

// SRE: LSR then EOR
var SRE = func(cpu *CPU, context *InstructionContext) {
	cpu.A ^= cpu.modify(context, func(operand byte) byte { return shiftRight(cpu, operand) })
	cpu.setZeroAndNegativeFlags(cpu.A)
}

// ANC: AND, then copy the negative flag to carry
var ANC = func(cpu *CPU, context *InstructionContext) {
	AND(cpu, context)
	cpu.CFlag = cpu.NFlag
}

// ALR: AND then LSR A
var ALR = func(cpu *CPU, context *InstructionContext) {
	cpu.A = shiftRight(cpu, cpu.A&cpu.read(context.Address))
}

// ARR: AND then ROR A, with carry and overflow from bits 6 and 5 of the
// result
var ARR = func(cpu *CPU, context *InstructionContext) {
	cpu.A &= cpu.read(context.Address)
	cpu.A = cpu.A>>1 | cpu.flagToInt(cpu.CFlag)<<7
	cpu.setZeroAndNegativeFlags(cpu.A)
	cpu.CFlag = cpu.A&0x40 != 0
	cpu.VFlag = (cpu.A>>6^cpu.A>>5)&0x01 != 0
}

// AXS (also called SBX): X = (A AND X) - operand, setting flags like CMP
var AXS = func(cpu *CPU, context *InstructionContext) {
	operand := cpu.read(context.Address)
	value := cpu.A & cpu.X
	compare(cpu, value, operand)
	cpu.X = value - operand
}

// LAS: A, X and SP = memory AND SP
var LAS = func(cpu *CPU, context *InstructionContext) {
	value := cpu.read(context.Address) & cpu.SP
	cpu.A, cpu.X, cpu.SP = value, value, value
	cpu.setZeroAndNegativeFlags(value)
}

// The next instructions are unstable on real hardware: their results
// depend on the chip and even its temperature. These are the most common
// results, and what emulators usually do.

// LXA (also called ATX): A and X = operand. On hardware, A is first ORed
// with a chip-dependent "magic" value; this uses $FF.
var LXA = func(cpu *CPU, context *InstructionContext) {
	LDA(cpu, context)
	cpu.X = cpu.A
}

// XAA (also called ANE): A = (A OR magic) AND X AND operand, with $EE as
// the magic value
var XAA = func(cpu *CPU, context *InstructionContext) {
	cpu.A = (cpu.A | 0xEE) & cpu.X & cpu.read(context.Address)
	cpu.setZeroAndNegativeFlags(cpu.A)
}

// SHY, SHX, AHX, and TAS store a register ANDed with the high byte of the
// target address plus 1. See storeHigh.
var SHY = func(cpu *CPU, context *InstructionContext) {
	storeHigh(cpu, context, cpu.Y, cpu.X)
}

var SHX = func(cpu *CPU, context *InstructionContext) {
	storeHigh(cpu, context, cpu.X, cpu.Y)
}

var AHX = func(cpu *CPU, context *InstructionContext) {
	storeHigh(cpu, context, cpu.A&cpu.X, cpu.Y)
}

// TAS (also called SHS): SP = A AND X, then store it like SHX
var TAS = func(cpu *CPU, context *InstructionContext) {
	cpu.SP = cpu.A & cpu.X
	storeHigh(cpu, context, cpu.SP, cpu.Y)
}

// storeHigh writes value AND (the high byte of the base address + 1) to
// an indexed address. When adding the index crosses a page, the 6502 uses
// the value it's storing as the high byte of the address.
func storeHigh(cpu *CPU, context *InstructionContext, value byte, index byte) {
	high := byte(context.Address >> 8)
	crossed := byte(context.Address) < index
	if !crossed {
		high++
	}
	value &= high

	address := context.Address
	if crossed {
		address = uint16(value)<<8 | address&0x00FF
	}
	cpu.write(address, value)
}

// branch jumps to the address the Relative addressing mode worked out if
// condition is true. Taking the branch takes a cycle, and crossing into
// another page takes one more, while the 6502 fixes up the high byte of
// the PC.
func branch(cpu *CPU, context *InstructionContext, condition bool) {
	if !condition {
		return
	}

	// A taken branch that stays on the same page doesn't poll for
	// interrupts on its last cycle, so an IRQ that arrives during it waits
	// until after the next instruction.
	if cpu.runIRQ && !cpu.prevRunIRQ {
		cpu.runIRQ = false
	}

	cpu.read(cpu.PC)
	if context.Address&0xFF00 != cpu.PC&0xFF00 {
		cpu.read(cpu.PC&0xFF00 | context.Address&0x00FF)
	}
	cpu.PC = context.Address
}

func compare(cpu *CPU, register byte, operand byte) {
	cpu.CFlag = register >= operand
	cpu.setZeroAndNegativeFlags(register - operand)
}

func decrement(cpu *CPU, target byte) byte {
	result := target - 1
	cpu.setZeroAndNegativeFlags(result)

	return result
}

func increment(cpu *CPU, target byte) byte {
	result := target + 1
	cpu.setZeroAndNegativeFlags(result)

	return result
}

func shiftLeft(cpu *CPU, operand byte) byte {
	cpu.CFlag = operand&0x80 != 0
	result := operand << 1
	cpu.setZeroAndNegativeFlags(result)
	return result
}

func shiftRight(cpu *CPU, operand byte) byte {
	cpu.CFlag = cpu.intToFlag(operand & 0x01)
	result := operand >> 1
	cpu.setZeroAndNegativeFlags(result)
	return result
}

func rotateLeft(cpu *CPU, operand byte) byte {
	flag := cpu.intToFlag(operand & 0x80)
	result := operand<<1 | cpu.flagToInt(cpu.CFlag)
	cpu.CFlag = flag
	cpu.setZeroAndNegativeFlags(result)
	return result
}

func rotateRight(cpu *CPU, operand byte) byte {
	flag := cpu.intToFlag(operand & 0x01)
	result := operand >> 1
	if cpu.CFlag {
		result = result | 0x80
	}
	cpu.CFlag = flag
	cpu.setZeroAndNegativeFlags(result)
	return result
}
