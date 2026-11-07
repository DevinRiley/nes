package main

import (
	"testing"
)

func TestLAXZeroPage(t *testing.T) {
	cpu := newTestCPU()
	cpu.Memory.Write(0, 0xA7)
	cpu.Memory.Write(1, 0x10)
	cpu.Memory.Write(0x10, 0x80)
	cpu.Exec()

	if cpu.A != 0x80 || cpu.X != 0x80 {
		t.Errorf("did not load A and X, got A:%02X X:%02X", cpu.A, cpu.X)
	}

	if cpu.NFlag != true || cpu.ZFlag != false {
		t.Error("did not correctly set flags")
	}

	if cpu.Cycles != 3 || cpu.PC != 2 {
		t.Error("did not correctly update cycles or PC")
	}
}

func TestLAXAbsoluteYPageCross(t *testing.T) {
	cpu := newTestCPU()
	cpu.Y = 0x01
	cpu.Memory.Write(0, 0xBF)
	cpu.Memory.Write(1, 0xFF)
	cpu.Memory.Write(2, 0x10)
	cpu.Memory.Write(0x1100, 0x07)
	cpu.Exec()

	if cpu.A != 0x07 || cpu.X != 0x07 {
		t.Errorf("did not load A and X, got A:%02X X:%02X", cpu.A, cpu.X)
	}

	if cpu.Cycles != 5 {
		t.Error("did not add cycle on page cross, got", cpu.Cycles)
	}
}

func TestSAXZeroPage(t *testing.T) {
	cpu := newTestCPU()
	cpu.A = 0xF0
	cpu.X = 0x3C
	cpu.ZFlag = true
	cpu.Memory.Write(0, 0x87)
	cpu.Memory.Write(1, 0x10)
	cpu.Exec()

	if value := cpu.Memory.Read(0x10); value != 0x30 {
		t.Error("did not store A AND X, got", value)
	}

	if cpu.ZFlag != true {
		t.Error("SAX should not affect flags")
	}

	if cpu.Cycles != 3 {
		t.Error("did not correctly update cycles")
	}
}

func TestDCPZeroPage(t *testing.T) {
	cpu := newTestCPU()
	cpu.A = 0x05
	cpu.Memory.Write(0, 0xC7)
	cpu.Memory.Write(1, 0x10)
	cpu.Memory.Write(0x10, 0x06)
	cpu.Exec()

	if value := cpu.Memory.Read(0x10); value != 0x05 {
		t.Error("did not decrement memory, got", value)
	}

	if cpu.ZFlag != true || cpu.CFlag != true {
		t.Error("did not compare A with decremented value")
	}

	if cpu.Cycles != 5 {
		t.Error("did not correctly update cycles")
	}
}

func TestISBZeroPage(t *testing.T) {
	cpu := newTestCPU()
	cpu.A = 0x10
	cpu.CFlag = true
	cpu.Memory.Write(0, 0xE7)
	cpu.Memory.Write(1, 0x10)
	cpu.Memory.Write(0x10, 0x04)
	cpu.Exec()

	if value := cpu.Memory.Read(0x10); value != 0x05 {
		t.Error("did not increment memory, got", value)
	}

	if cpu.A != 0x0B {
		t.Error("did not subtract incremented value, got", cpu.A)
	}

	if cpu.Cycles != 5 {
		t.Error("did not correctly update cycles")
	}
}

func TestSLOZeroPage(t *testing.T) {
	cpu := newTestCPU()
	cpu.A = 0x01
	cpu.Memory.Write(0, 0x07)
	cpu.Memory.Write(1, 0x10)
	cpu.Memory.Write(0x10, 0x81)
	cpu.Exec()

	if value := cpu.Memory.Read(0x10); value != 0x02 {
		t.Error("did not shift memory left, got", value)
	}

	if cpu.A != 0x03 || cpu.CFlag != true {
		t.Errorf("did not OR shifted value into A, got A:%02X C:%v", cpu.A, cpu.CFlag)
	}
}

func TestRLAZeroPage(t *testing.T) {
	cpu := newTestCPU()
	cpu.A = 0x0F
	cpu.CFlag = true
	cpu.Memory.Write(0, 0x27)
	cpu.Memory.Write(1, 0x10)
	cpu.Memory.Write(0x10, 0x82)
	cpu.Exec()

	if value := cpu.Memory.Read(0x10); value != 0x05 {
		t.Error("did not rotate memory left, got", value)
	}

	if cpu.A != 0x05 || cpu.CFlag != true {
		t.Errorf("did not AND rotated value into A, got A:%02X C:%v", cpu.A, cpu.CFlag)
	}
}

func TestSREZeroPage(t *testing.T) {
	cpu := newTestCPU()
	cpu.A = 0xFF
	cpu.Memory.Write(0, 0x47)
	cpu.Memory.Write(1, 0x10)
	cpu.Memory.Write(0x10, 0x03)
	cpu.Exec()

	if value := cpu.Memory.Read(0x10); value != 0x01 {
		t.Error("did not shift memory right, got", value)
	}

	if cpu.A != 0xFE || cpu.CFlag != true {
		t.Errorf("did not EOR shifted value into A, got A:%02X C:%v", cpu.A, cpu.CFlag)
	}
}

func TestRRAZeroPage(t *testing.T) {
	cpu := newTestCPU()
	cpu.A = 0x10
	cpu.CFlag = false
	cpu.Memory.Write(0, 0x67)
	cpu.Memory.Write(1, 0x10)
	cpu.Memory.Write(0x10, 0x03)
	cpu.Exec()

	if value := cpu.Memory.Read(0x10); value != 0x01 {
		t.Error("did not rotate memory right, got", value)
	}

	// ROR shifts bit 0 into carry, which ADC then adds: $10 + $01 + 1
	if cpu.A != 0x12 {
		t.Error("did not add rotated value with carry, got", cpu.A)
	}
}

func TestUnofficialRMWCycles(t *testing.T) {
	// every read-modify-write combo opcode shares the same timing per column
	cycles := map[byte]uint{0x03: 8, 0x07: 5, 0x0F: 6, 0x13: 8, 0x17: 6, 0x1B: 7, 0x1F: 7}
	for _, base := range []byte{0x00, 0x20, 0x40, 0x60, 0xC0, 0xE0} {
		for column, expected := range cycles {
			opcode := base + column
			if instruction := instructionMap[opcode]; instruction.Cycles != expected || instruction.AddCycleOnPageCross {
				t.Errorf("opcode $%02X has %d cycles, expected %d with no page cross penalty",
					opcode, instruction.Cycles, expected)
			}
		}
	}
}

func TestSBCUnofficialImmediate(t *testing.T) {
	cpu := newTestCPU()
	cpu.A = 0x10
	cpu.CFlag = true
	cpu.Memory.Write(0, 0xEB)
	cpu.Memory.Write(1, 0x01)
	cpu.Exec()

	if cpu.A != 0x0F || cpu.Cycles != 2 || cpu.PC != 2 {
		t.Errorf("did not behave like SBC immediate, got A:%02X cycles:%d PC:%d", cpu.A, cpu.Cycles, cpu.PC)
	}
}

func TestNOPAbsoluteXPageCross(t *testing.T) {
	cpu := newTestCPU()
	cpu.X = 0x01
	cpu.Memory.Write(0, 0x1C)
	cpu.Memory.Write(1, 0xFF)
	cpu.Memory.Write(2, 0x10)
	cpu.Exec()

	if cpu.PC != 3 {
		t.Error("did not skip operand bytes, got PC", cpu.PC)
	}

	if cpu.Cycles != 5 {
		t.Error("did not add cycle on page cross, got", cpu.Cycles)
	}
}

func TestNOPZeroPage(t *testing.T) {
	cpu := newTestCPU()
	cpu.Memory.Write(0, 0x04)
	cpu.Memory.Write(1, 0x10)
	cpu.Exec()

	if cpu.PC != 2 || cpu.Cycles != 3 {
		t.Errorf("did not correctly update PC or cycles, got PC:%d cycles:%d", cpu.PC, cpu.Cycles)
	}
}
