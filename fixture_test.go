package nes

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
)

type cpuState struct {
	PC     uint16
	A      uint8
	X      uint8
	Y      uint8
	P      uint8
	SP     uint8
	Cycles uint
}

func (s cpuState) String() string {
	return fmt.Sprintf("PC:%04X A:%02X X:%02X Y:%02X P:%02X SP:%02X CYC:%d",
		s.PC, s.A, s.X, s.Y, s.P, s.SP, s.Cycles)
}

func parseHex(t *testing.T, line string, field string, bits int) uint64 {
	value, err := strconv.ParseUint(field, 16, bits)
	if err != nil {
		t.Fatalf("could not parse %q in log line: %s", field, line)
	}
	return value
}

// parseLogLine reads the CPU state from a line of nestest.log, e.g.
// C000  4C F5 C5  JMP $C5F5                       A:00 X:00 Y:00 P:24 SP:FD PPU:  0,  0 CYC:7
func parseLogLine(t *testing.T, line string) cpuState {
	cycles, err := strconv.ParseUint(strings.TrimSpace(line[strings.Index(line, "CYC:")+4:]), 10, 64)
	if err != nil {
		t.Fatalf("could not parse cycles in log line: %s", line)
	}

	return cpuState{
		PC:     uint16(parseHex(t, line, line[0:4], 16)),
		A:      uint8(parseHex(t, line, line[50:52], 8)),
		X:      uint8(parseHex(t, line, line[55:57], 8)),
		Y:      uint8(parseHex(t, line, line[60:62], 8)),
		P:      uint8(parseHex(t, line, line[65:67], 8)),
		SP:     uint8(parseHex(t, line, line[71:73], 8)),
		Cycles: uint(cycles),
	}
}

func TestFixtureRom(t *testing.T) {
	logFile, err := os.Open("nestest.log")
	if err != nil {
		t.Fatal(err)
	}
	defer logFile.Close()

	cpu := loadTestRom()
	// The reset sequence takes 7 cycles before the first instruction
	cpu.Cycles = 7

	scanner := bufio.NewScanner(logFile)
	for lineNumber := 1; scanner.Scan(); lineNumber++ {
		line := scanner.Text()
		expected := parseLogLine(t, line)
		actual := cpuState{
			PC:     cpu.PC,
			A:      cpu.A,
			X:      cpu.X,
			Y:      cpu.Y,
			P:      cpu.flagsToByte(),
			SP:     cpu.SP,
			Cycles: cpu.Cycles,
		}

		if actual != expected {
			t.Fatalf("mismatch at nestest.log line %d:\n%s\nexpected %v\n     got %v",
				lineNumber, line, expected, actual)
		}

		cpu.Exec()
	}

	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}

	// nestest stores the number of the first failing test in $02 (official
	// opcodes) and $03 (unofficial opcodes), or 0 if everything passed
	if code := cpu.Memory.Read(0x02); code != 0 {
		t.Errorf("nestest reported official opcode failure $%02X", code)
	}
	if code := cpu.Memory.Read(0x03); code != 0 {
		t.Errorf("nestest reported unofficial opcode failure $%02X", code)
	}
}

func loadTestRom() *CPU {
	rom, err := LoadROM("nestest.nes")
	if err != nil {
		panic(fmt.Sprintf("Error loading rom: %v", err))
	}

	mapper, err := NewMapper(rom)
	if err != nil {
		panic(err)
	}

	cpu := NewCPU(NewBus(mapper))
	cpu.PC = 0xC000
	cpu.byteToFlags(0x24)

	return cpu
}
