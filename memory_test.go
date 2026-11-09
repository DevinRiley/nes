package main

import (
	"testing"
)

func newTestNROM(prgSize int) *NROM {
	prg := make([]byte, prgSize)
	for i := range prg {
		prg[i] = byte(i >> 8)
	}

	mapper, err := NewNROM(&ROM{PRGData: prg})
	if err != nil {
		panic(err)
	}

	return mapper
}

func TestBusRAMIsMirrored(t *testing.T) {
	bus := NewBus(newTestNROM(0x4000))
	bus.Write(0x0123, 0x17)

	for _, address := range []uint16{0x0123, 0x0923, 0x1123, 0x1923} {
		if value := bus.Read(address); value != 0x17 {
			t.Errorf("expected $%04X to mirror $0123, got %X", address, value)
		}
	}
}

func TestBusRAMMirrorWritesReachRAM(t *testing.T) {
	bus := NewBus(newTestNROM(0x4000))
	bus.Write(0x1FFF, 0x42)

	if value := bus.Read(0x07FF); value != 0x42 {
		t.Error("write to RAM mirror did not reach RAM, got", value)
	}
}

func TestBusStackUsesRAM(t *testing.T) {
	cpu := NewCPU(NewBus(newTestNROM(0x4000)))
	cpu.stackPush(0x17)

	if value := cpu.Memory.Read(0x0900 | uint16(cpu.SP+1)); value != 0x17 {
		t.Error("stack push not visible through RAM mirror, got", value)
	}
}

func TestBusForwardsCartridgeSpaceToMapper(t *testing.T) {
	bus := NewBus(newTestNROM(0x8000))

	if value := bus.Read(0xC100); value != 0x41 {
		t.Error("did not read PRG ROM through mapper, got", value)
	}

	bus.Write(0x6000, 0x99)
	if value := bus.Read(0x6000); value != 0x99 {
		t.Error("did not write PRG RAM through mapper, got", value)
	}
}

func TestNROM16KBIsMirrored(t *testing.T) {
	mapper := newTestNROM(0x4000)

	if mapper.Read(0x8100) != 0x01 || mapper.Read(0xC100) != 0x01 {
		t.Error("16KB PRG ROM not mirrored into $C000-$FFFF")
	}

	if mapper.Read(0xFFFF) != 0x3F {
		t.Error("did not read last byte of 16KB PRG ROM at $FFFF, got", mapper.Read(0xFFFF))
	}
}

func TestNROM32KBIsNotMirrored(t *testing.T) {
	mapper := newTestNROM(0x8000)

	if mapper.Read(0x8100) != 0x01 || mapper.Read(0xC100) != 0x41 {
		t.Error("32KB PRG ROM mapped incorrectly")
	}
}

func TestNROMIgnoresWritesToROM(t *testing.T) {
	mapper := newTestNROM(0x4000)
	mapper.Write(0x8100, 0xFF)

	if value := mapper.Read(0x8100); value != 0x01 {
		t.Error("write to PRG ROM changed its contents, got", value)
	}
}

func TestNROMRejectsBadPRGSize(t *testing.T) {
	if _, err := NewNROM(&ROM{PRGData: make([]byte, 0x1000)}); err == nil {
		t.Error("expected error for 4KB PRG ROM")
	}
}

func TestNewMapperRejectsUnsupportedMapper(t *testing.T) {
	if _, err := NewMapper(&ROM{Mapper: 5, PRGData: make([]byte, 0x4000)}); err == nil {
		t.Error("expected error for unsupported mapper")
	}
}

func TestBusOpenBus(t *testing.T) {
	bus := NewBus(newTestNROM(0x4000))
	bus.Write(0x0010, 0x5A)
	bus.Read(0x0010)

	// nothing responds at these addresses, so the last value stays on the bus
	for _, address := range []uint16{0x4000, 0x4018, 0x5000} {
		if value := bus.Read(address); value != 0x5A {
			t.Errorf("$%04X should read open bus $5A, got %02X", address, value)
		}
	}

	// the controllers only drive the low bits
	bus.Write(0x4016, 0)
	bus.Read(0x0010)
	if value := bus.Read(0x4016); value&0xE0 != 0x5A&0xE0 {
		t.Errorf("controller reads should keep the upper bits of open bus, got %02X", value)
	}
}
