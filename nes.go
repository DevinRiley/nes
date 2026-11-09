package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Mirroring is how the PPU's 2KB of nametable RAM is mapped onto its four
// nametables. The values match bit 0 of the iNES flags 6 byte.
// See: https://www.nesdev.org/wiki/Mirroring
type Mirroring int

const (
	Horizontal        Mirroring = iota // $2000 = $2400 and $2800 = $2C00
	Vertical                           // $2000 = $2800 and $2400 = $2C00
	SingleScreenLower                  // all four are the first nametable
	SingleScreenUpper                  // all four are the second nametable
)

type TVSystem int

const (
	NTSC TVSystem = iota
	PAL
)

type ROM struct {
	Mirroring       Mirroring
	CartridgeMemory bool
	Trainer         bool
	FourScreen      bool
	Mapper          uint8
	VSUnisystem     bool
	NES2Format      bool
	TVSystem        TVSystem
	PRGSize         uint
	CHRSize         uint
	PRGData         []byte
	CHRData         []byte
}

// ## Flags 6 #
//76543210
//||||||||
//|||||||+- Mirroring: 0: horizontal (vertical arrangement) (CIRAM A10 = PPU A11)
//|||||||              1: vertical (horizontal arrangement) (CIRAM A10 = PPU A10)
//||||||+-- 1: Cartridge contains battery-backed PRG RAM ($6000-7FFF) or other persistent memory
//|||||+--- 1: 512-byte trainer at $7000-$71FF (stored before PRG data)
//||||+---- 1: Ignore mirroring control or above mirroring bit; instead provide four-screen VRAM
//++++----- Lower nybble of mapper number

func parseFlags6Mirroring(flags byte) Mirroring {
	// Right-most bit position
	return Mirroring(flags & 0x01)
}

func parseFlags6CartridgeMemory(flags byte) bool {
	// Second bit position from the right
	return (uint8(flags>>1) & 0x01) == 1
}

func parseFlags6Trainer(flags byte) bool {
	// 512-byte trainer at $7000-$71FF (stored before PRG data)
	// third bit position from the right
	return (uint8(flags>>2) & 0x01) == 1
}

func parseFlags6FourScreen(flags byte) bool {
	// Ignore mirroring control or above mirroring bit; instead provide four-screen VRAM
	// fourth bit position from the right
	return (uint8(flags>>3) & 0x01) == 1
}

func parseFlags6MapperLowerNibble(flags byte) uint8 {
	// Lower nibble of mapper number
	return uint8(flags>>4) & 0x0F
}

// # Flags 7 #
// 76543210
// ||||||||
// |||||||+- VS Unisystem
// ||||||+-- PlayChoice-10 (8KB of Hint Screen data stored after CHR data)
// ||||++--- If equal to 2, flags 8-15 are in NES 2.0 format
// ++++----- Upper nybble of mapper number

func parseFlags7VSUnisystem(flags byte) bool {
	// Right-most bit position
	return (uint8(flags) & 0x01) == 1
}

func parseFlags7NES2RomFormat(flags byte) bool {
	// Third and fourth bit position from the right
	return (flags>>2)&0x03 == 2
}

func parseFlags7MapperUpperNibble(flags byte) uint8 {
	return uint8(flags >> 4)
}

// # Flags 9 #
// 76543210
//||||||||
//|||||||+- TV system (0: NTSC; 1: PAL)
//+++++++-- Reserved, set to zero

func parseFlags9TVSystem(flags byte) TVSystem {
	return TVSystem(uint8(flags) & 0x01)
}

func parsePrgRomSize(size byte) uint {
	// value is in 16kB blocks
	return uint(size) * 16384
}

func parseChrRomSize(size byte) uint {
	// value is in 8kB blocks
	return uint(size) * 8192
}

func validateHeader(header []byte) error {
	magicHeader := []byte{'N', 'E', 'S', 0x1A}

	for i, _ := range magicHeader {
		if header[i] != magicHeader[i] {
			return errors.New("Does not contain magic header!")
		}
	}

	return nil
}

func parseMapper(flags []byte) uint8 {
	lower := parseFlags6MapperLowerNibble(flags[0])
	upper := parseFlags7MapperUpperNibble(flags[1])

	return (upper << 4) | lower
}

func parseRom(file io.Reader) (*ROM, error) {
	var rom ROM

	header := make([]byte, 16)
	if _, err := io.ReadFull(file, header); err != nil {
		return nil, fmt.Errorf("reading header: %w", err)
	}

	if err := validateHeader(header); err != nil {
		return nil, err
	}

	rom.PRGSize = parsePrgRomSize(header[4])
	rom.CHRSize = parseChrRomSize(header[5])
	rom.Mirroring = parseFlags6Mirroring(header[6])
	rom.CartridgeMemory = parseFlags6CartridgeMemory(header[6])
	rom.Trainer = parseFlags6Trainer(header[6])
	rom.FourScreen = parseFlags6FourScreen(header[6])
	rom.Mapper = parseMapper(header[6:8])
	rom.VSUnisystem = parseFlags7VSUnisystem(header[7])
	rom.NES2Format = parseFlags7NES2RomFormat(header[7])
	rom.TVSystem = parseFlags9TVSystem(header[9])

	// read in trainer if it exists -- currently unused
	if rom.Trainer {
		trainer := make([]byte, 512)
		if _, err := io.ReadFull(file, trainer); err != nil {
			return nil, fmt.Errorf("reading trainer: %w", err)
		}
	}

	// read in PRG Data
	rom.PRGData = make([]byte, rom.PRGSize)
	if _, err := io.ReadFull(file, rom.PRGData); err != nil {
		return nil, fmt.Errorf("reading PRG data: %w", err)
	}

	// read in CHR Data. A CHR size of 0 means the cartridge has CHR RAM instead
	rom.CHRData = make([]byte, rom.CHRSize)
	if _, err := io.ReadFull(file, rom.CHRData); err != nil {
		return nil, fmt.Errorf("reading CHR data: %w", err)
	}

	return &rom, nil
}

func loadRom(path string) (*ROM, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	return parseRom(file)
}

func printRom(rom *ROM) {
	fmt.Printf("%+v\n", rom)
}

func loadTestRom() *CPU {
	rom, err := loadRom("nestest.nes")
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

func main() {
	overscan := flag.Bool("overscan", false, "show all 240 lines, including the top and bottom 8 that TVs hid")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: nes [-overscan] <rom.nes>")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	path := flag.Arg(0)

	rom, err := loadRom(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error loading rom:", err)
		os.Exit(1)
	}

	console, err := NewConsole(rom)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if err := runWindow(console, filepath.Base(path), *overscan); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
