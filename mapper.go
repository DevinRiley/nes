package nes

import (
	"fmt"
	"math"
)

// Mapper is the cartridge hardware. It decides what lives in the CPU's
// cartridge address space ($4020-$FFFF) through Read and Write, and in the
// PPU's pattern tables ($0000-$1FFF) through PPURead and PPUWrite. Writes to
// ROM are how many mappers receive bank switching commands, and some
// mappers can change the nametable mirroring at runtime.
//
// See: https://www.nesdev.org/wiki/Mapper
type Mapper interface {
	Memory
	PPURead(address uint16) byte
	PPUWrite(address uint16, value byte)
	Mirroring() Mirroring

	// saveState and loadState copy the cartridge's RAM and the mapper's
	// registers to and from a mapperState
	saveState(state *mapperState)
	loadState(state *mapperState)

	// memory returns the cartridge's memory. Mappers differ in how they
	// handle writes, which is how they switch banks, but reads all work
	// the same way, through the banks they've mapped. So the bus and PPU,
	// which read the cartridge millions of times a second, read it
	// directly, which is faster than going through this interface.
	memory() *cartridge
}

// mapperState is everything about a cartridge that changes: its RAM, the
// banks that are mapped, and the registers of whichever mapper it has.
// It's plain data, so it can be saved by copying it. See State.
type mapperState struct {
	cartridge cartridgeState
	chrRAM    [0x2000]byte
	mmc1      mmc1State
	mmc3      mmc3State
}

// ppuBusWatcher is a mapper that watches every address the PPU puts on its
// bus, along with when, in PPU dots. MMC3 uses this to count scanlines.
type ppuBusWatcher interface {
	PPUBus(address uint16, dot uint64)
}

// irqSource is a mapper that can interrupt the CPU.
type irqSource interface {
	IRQ() bool
}

// irqPredictor is a mapper whose IRQ comes from watching the PPU. It can
// tell how many dots the PPU can run before the IRQ might be raised, so
// the PPU can run behind the CPU until then.
type irqPredictor interface {
	dotsBeforeIRQ() uint64
}

func NewMapper(rom *ROM) (Mapper, error) {
	switch rom.Mapper {
	case 0:
		return NewNROM(rom)
	case 1:
		return NewMMC1(rom)
	case 2:
		return NewUxROM(rom)
	case 3:
		return NewCNROM(rom)
	case 4:
		return NewMMC3(rom)
	case 7:
		return NewAxROM(rom)
	default:
		return nil, fmt.Errorf("unsupported mapper %d", rom.Mapper)
	}
}

// cartridge is the memory every mapper has: PRG ROM, 8KB of PRG RAM at
// $6000-$7FFF, and CHR ROM or RAM. PRG ROM is mapped into the CPU's address
// space in 8KB windows, and CHR into the PPU's in 1KB windows, which is
// fine grained enough for any mapper's banks. Mappers embed it and switch
// banks by calling mapPRG and mapCHR.
type cartridge struct {
	cartridgeState

	PRGROM   []byte
	CHR      []byte
	CHRIsRAM bool
}

type cartridgeState struct {
	PRGRAM    [0x2000]byte
	mirroring Mirroring

	prgBanks [4]int // offsets into PRGROM for $8000, $A000, $C000, $E000
	chrBanks [8]int // offsets into CHR for each 1KB of $0000-$1FFF
}

func newCartridge(rom *ROM) (cartridge, error) {
	c := cartridge{PRGROM: rom.PRGData, CHR: rom.CHRData}
	c.mirroring = rom.Mirroring

	if len(c.PRGROM) == 0 || len(c.PRGROM)%0x2000 != 0 {
		return c, fmt.Errorf("PRG ROM must be a multiple of 8KB, got %d bytes", len(c.PRGROM))
	}
	if len(c.CHR) == 0 {
		c.CHR = make([]byte, 0x2000)
		c.CHRIsRAM = true
	} else if len(c.CHR)%0x2000 != 0 {
		return c, fmt.Errorf("CHR ROM must be a multiple of 8KB, got %d bytes", len(c.CHR))
	}

	c.mapPRG(0x8000, 0x8000, 0)
	c.mapCHR(0x0000, 0x2000, 0)
	return c, nil
}

// mapPRG maps bank number bank, of the given size, at address. Bank numbers
// wrap around the size of the ROM, and negative banks count back from the
// end, so -1 is the last bank.
func (c *cartridge) mapPRG(address uint16, size int, bank int) {
	first := int(address-0x8000) / 0x2000
	for i := 0; i < size/0x2000; i++ {
		c.prgBanks[first+i] = wrap(bank*size+i*0x2000, len(c.PRGROM))
	}
}

// mapCHR maps bank number bank, of the given size, at PPU address address.
func (c *cartridge) mapCHR(address uint16, size int, bank int) {
	first := int(address) / 0x0400
	for i := 0; i < size/0x0400; i++ {
		c.chrBanks[first+i] = wrap(bank*size+i*0x0400, len(c.CHR))
	}
}

// wrap returns offset modulo length, wrapping negative offsets from the end.
func wrap(offset, length int) int {
	return (offset%length + length) % length
}

func (c *cartridge) Read(address uint16) byte {
	switch {
	case address >= 0x8000:
		return c.PRGROM[c.prgBanks[(address-0x8000)/0x2000]+int(address&0x1FFF)]
	case address >= 0x6000:
		return c.PRGRAM[address-0x6000]
	default:
		return 0
	}
}

func (c *cartridge) Write(address uint16, value byte) {
	// PRG ROM is read only, so only PRG RAM can be written
	if address >= 0x6000 && address < 0x8000 {
		c.PRGRAM[address-0x6000] = value
	}
}

func (c *cartridge) PPURead(address uint16) byte {
	address &= 0x1FFF
	return c.CHR[c.chrBanks[address/0x0400]+int(address&0x03FF)]
}

func (c *cartridge) PPUWrite(address uint16, value byte) {
	if c.CHRIsRAM {
		address &= 0x1FFF
		c.CHR[c.chrBanks[address/0x0400]+int(address&0x03FF)] = value
	}
}

func (c *cartridge) Mirroring() Mirroring {
	return c.mirroring
}

func (c *cartridge) memory() *cartridge {
	return c
}

func (c *cartridge) saveState(state *mapperState) {
	state.cartridge = c.cartridgeState
	if c.CHRIsRAM {
		copy(state.chrRAM[:], c.CHR)
	}
}

func (c *cartridge) loadState(state *mapperState) {
	c.cartridgeState = state.cartridge
	if c.CHRIsRAM {
		copy(c.CHR, state.chrRAM[:])
	}
}

// NROM (mapper 0) has no bank switching. 16KB or 32KB of PRG ROM is mapped
// at $8000-$FFFF, with a 16KB ROM mirrored into both halves, and 8KB of
// CHR ROM or RAM.
//
// See: https://www.nesdev.org/wiki/NROM
type NROM struct {
	cartridge
}

func NewNROM(rom *ROM) (*NROM, error) {
	if len(rom.PRGData) != 0x4000 && len(rom.PRGData) != 0x8000 {
		return nil, fmt.Errorf("NROM expects 16KB or 32KB of PRG ROM, got %d bytes", len(rom.PRGData))
	}
	if len(rom.CHRData) != 0 && len(rom.CHRData) != 0x2000 {
		return nil, fmt.Errorf("NROM expects 8KB of CHR ROM, got %d bytes", len(rom.CHRData))
	}

	c, err := newCartridge(rom)
	if err != nil {
		return nil, err
	}
	return &NROM{c}, nil
}

// UxROM (mapper 2) switches a 16KB PRG bank at $8000-$BFFF, with the last
// bank fixed at $C000-$FFFF. Writing anywhere in $8000-$FFFF selects the
// bank. It usually has 8KB of CHR RAM.
//
// See: https://www.nesdev.org/wiki/UxROM
type UxROM struct {
	cartridge
}

func NewUxROM(rom *ROM) (*UxROM, error) {
	c, err := newCartridge(rom)
	if err != nil {
		return nil, err
	}
	c.mapPRG(0x8000, 0x4000, 0)
	c.mapPRG(0xC000, 0x4000, -1)
	return &UxROM{c}, nil
}

func (m *UxROM) Write(address uint16, value byte) {
	if address < 0x8000 {
		m.cartridge.Write(address, value)
		return
	}
	m.mapPRG(0x8000, 0x4000, int(value))
}

// CNROM (mapper 3) has fixed PRG ROM like NROM, and switches 8KB CHR banks.
// Writing anywhere in $8000-$FFFF selects the bank.
//
// See: https://www.nesdev.org/wiki/CNROM
type CNROM struct {
	cartridge
}

func NewCNROM(rom *ROM) (*CNROM, error) {
	c, err := newCartridge(rom)
	if err != nil {
		return nil, err
	}
	// a 16KB ROM is mirrored into both halves
	c.mapPRG(0x8000, 0x4000, 0)
	c.mapPRG(0xC000, 0x4000, 1)
	return &CNROM{c}, nil
}

func (m *CNROM) Write(address uint16, value byte) {
	if address < 0x8000 {
		m.cartridge.Write(address, value)
		return
	}
	m.mapCHR(0x0000, 0x2000, int(value))
}

// AxROM (mapper 7) switches 32KB PRG banks, and uses single screen
// mirroring with a switchable nametable. Writing anywhere in $8000-$FFFF
// selects both: ...M .PPP
//
// See: https://www.nesdev.org/wiki/AxROM
type AxROM struct {
	cartridge
}

func NewAxROM(rom *ROM) (*AxROM, error) {
	c, err := newCartridge(rom)
	if err != nil {
		return nil, err
	}
	c.mirroring = SingleScreenLower
	return &AxROM{c}, nil
}

func (m *AxROM) Write(address uint16, value byte) {
	if address < 0x8000 {
		m.cartridge.Write(address, value)
		return
	}

	m.mapPRG(0x8000, 0x8000, int(value&0x07))
	if value&0x10 != 0 {
		m.mirroring = SingleScreenUpper
	} else {
		m.mirroring = SingleScreenLower
	}
}

// MMC1 (mapper 1) has four 5-bit registers, written one bit at a time
// through a shift register: five writes to $8000-$FFFF, least significant
// bit first. The address of the fifth write picks the register:
//
//	$8000-$9FFF  control: CPPMM (CHR mode, PRG mode, mirroring)
//	$A000-$BFFF  CHR bank 0
//	$C000-$DFFF  CHR bank 1
//	$E000-$FFFF  PRG bank
//
// Writing a value with bit 7 set resets the shift register.
//
// Not supported: the 512KB SUROM boards (Dragon Warrior III and IV) that
// use CHR bank bits to select PRG banks, and ignoring writes on consecutive
// CPU cycles, which this emulator's instructions don't do.
//
// See: https://www.nesdev.org/wiki/MMC1
type MMC1 struct {
	cartridge
	mmc1State
}

type mmc1State struct {
	shift      byte
	shiftCount int

	control  byte
	chrBank0 byte
	chrBank1 byte
	prgBank  byte
}

func NewMMC1(rom *ROM) (*MMC1, error) {
	c, err := newCartridge(rom)
	if err != nil {
		return nil, err
	}
	// MMC1 starts with the last PRG bank fixed at $C000, so the reset
	// vector is always there
	m := &MMC1{cartridge: c}
	m.control = 0x0C
	m.updateBanks()
	return m, nil
}

func (m *MMC1) Write(address uint16, value byte) {
	if address < 0x8000 {
		m.cartridge.Write(address, value)
		return
	}

	if value&0x80 != 0 {
		m.shift = 0
		m.shiftCount = 0
		m.control |= 0x0C
		m.updateBanks()
		return
	}

	m.shift |= (value & 0x01) << m.shiftCount
	m.shiftCount++
	if m.shiftCount < 5 {
		return
	}

	switch (address >> 13) & 0x03 {
	case 0:
		m.control = m.shift
	case 1:
		m.chrBank0 = m.shift
	case 2:
		m.chrBank1 = m.shift
	case 3:
		// bit 4 enables PRG RAM on some boards; PRG RAM is always enabled here
		m.prgBank = m.shift & 0x0F
	}
	m.shift = 0
	m.shiftCount = 0
	m.updateBanks()
}

func (m *MMC1) saveState(state *mapperState) {
	m.cartridge.saveState(state)
	state.mmc1 = m.mmc1State
}

func (m *MMC1) loadState(state *mapperState) {
	m.cartridge.loadState(state)
	m.mmc1State = state.mmc1
}

func (m *MMC1) updateBanks() {
	switch m.control & 0x03 {
	case 0:
		m.mirroring = SingleScreenLower
	case 1:
		m.mirroring = SingleScreenUpper
	case 2:
		m.mirroring = Vertical
	case 3:
		m.mirroring = Horizontal
	}

	switch (m.control >> 2) & 0x03 {
	case 0, 1:
		// switch 32KB at $8000, ignoring the low bit of the bank number
		m.mapPRG(0x8000, 0x8000, int(m.prgBank>>1))
	case 2:
		// fix the first bank at $8000 and switch 16KB at $C000
		m.mapPRG(0x8000, 0x4000, 0)
		m.mapPRG(0xC000, 0x4000, int(m.prgBank))
	case 3:
		// switch 16KB at $8000 and fix the last bank at $C000
		m.mapPRG(0x8000, 0x4000, int(m.prgBank))
		m.mapPRG(0xC000, 0x4000, -1)
	}

	if m.control&0x10 == 0 {
		// switch 8KB, ignoring the low bit of the bank number
		m.mapCHR(0x0000, 0x2000, int(m.chrBank0>>1))
	} else {
		// switch two separate 4KB banks
		m.mapCHR(0x0000, 0x1000, int(m.chrBank0))
		m.mapCHR(0x1000, 0x1000, int(m.chrBank1))
	}
}

// MMC3 (mapper 4) switches two 8KB PRG banks and six CHR banks (two 2KB
// and four 1KB), and has a counter that interrupts the CPU after a given
// number of scanlines, which games use for status bars and split screens.
// Its registers are in pairs, picked by the address and whether it's even
// or odd:
//
//	$8000  bank select: which bank register $8001 writes, and the modes
//	$8001  bank data
//	$A000  mirroring
//	$A001  PRG RAM protect, which is ignored, since games don't need it
//	$C000  IRQ latch: the number of scanlines to count
//	$C001  IRQ reload: reload the counter on its next clock
//	$E000  IRQ disable, which also acknowledges the IRQ
//	$E001  IRQ enable
//
// Not supported: four-screen mirroring, which a few games use with extra
// VRAM on the cartridge.
//
// See: https://www.nesdev.org/wiki/MMC3
type MMC3 struct {
	cartridge
	mmc3State
}

type mmc3State struct {
	bankSelect byte
	registers  [8]byte

	irqLatch   byte
	irqCounter byte
	irqReload  bool
	irqEnabled bool
	irq        bool

	// The counter is clocked when PPU address line 12 rises after being
	// low for a while
	a12High     bool
	a12LowSince uint64
}

// a12LowDots is how long A12 has to be low before rising clocks the
// counter. The MMC3 filters out shorter drops, like the ones between
// sprite pattern fetches, by waiting for a few CPU cycles.
const a12LowDots = 10

func NewMMC3(rom *ROM) (*MMC3, error) {
	c, err := newCartridge(rom)
	if err != nil {
		return nil, err
	}
	m := &MMC3{cartridge: c}
	m.updateBanks()
	return m, nil
}

func (m *MMC3) saveState(state *mapperState) {
	m.cartridge.saveState(state)
	state.mmc3 = m.mmc3State
}

func (m *MMC3) loadState(state *mapperState) {
	m.cartridge.loadState(state)
	m.mmc3State = state.mmc3
}

func (m *MMC3) Write(address uint16, value byte) {
	if address < 0x8000 {
		m.cartridge.Write(address, value)
		return
	}

	even := address&0x01 == 0
	switch address & 0xE000 {
	case 0x8000:
		if even {
			m.bankSelect = value
		} else {
			m.registers[m.bankSelect&0x07] = value
		}
		m.updateBanks()
	case 0xA000:
		if even {
			if value&0x01 == 0 {
				m.mirroring = Vertical
			} else {
				m.mirroring = Horizontal
			}
		}
	case 0xC000:
		if even {
			m.irqLatch = value
		} else {
			m.irqCounter = 0
			m.irqReload = true
		}
	case 0xE000:
		m.irqEnabled = !even
		if even {
			m.irq = false
		}
	}
}

// updateBanks maps the banks the registers select. Bit 6 of bank select
// swaps the switchable PRG bank at $8000 with the fixed second to last
// bank at $C000, and bit 7 swaps the 2KB and 1KB halves of CHR.
func (m *MMC3) updateBanks() {
	r := m.registers
	if m.bankSelect&0x40 == 0 {
		m.mapPRG(0x8000, 0x2000, int(r[6]&0x3F))
		m.mapPRG(0xC000, 0x2000, -2)
	} else {
		m.mapPRG(0x8000, 0x2000, -2)
		m.mapPRG(0xC000, 0x2000, int(r[6]&0x3F))
	}
	m.mapPRG(0xA000, 0x2000, int(r[7]&0x3F))
	m.mapPRG(0xE000, 0x2000, -1)

	twoKB, oneKB := uint16(0x0000), uint16(0x1000)
	if m.bankSelect&0x80 != 0 {
		twoKB, oneKB = oneKB, twoKB
	}
	// the 2KB banks are numbered in 1KB units, ignoring the low bit
	m.mapCHR(twoKB, 0x0800, int(r[0]>>1))
	m.mapCHR(twoKB+0x0800, 0x0800, int(r[1]>>1))
	for i := uint16(0); i < 4; i++ {
		m.mapCHR(oneKB+i*0x0400, 0x0400, int(r[2+i]))
	}
}

// PPUBus watches PPU address line 12 to clock the scanline counter. While
// rendering with backgrounds at $0000 and sprites at $1000, it rises once
// per scanline, when the sprite fetches start.
func (m *MMC3) PPUBus(address uint16, dot uint64) {
	if address&0x1000 == 0 {
		if m.a12High {
			m.a12LowSince = dot
		}
		m.a12High = false
		return
	}

	if !m.a12High && dot-m.a12LowSince >= a12LowDots {
		m.clockCounter()
	}
	m.a12High = true
}

// clockCounter reloads the counter when it's 0 or a reload was asked for,
// and otherwise decrements it. Then if it's 0, it raises an IRQ. This is
// the newer MMC3 behavior, in games like Super Mario Bros. 3, where a
// latch of 0 raises an IRQ on every scanline.
func (m *MMC3) clockCounter() {
	if m.irqCounter == 0 || m.irqReload {
		m.irqCounter = m.irqLatch
		m.irqReload = false
	} else {
		m.irqCounter--
	}
	if m.irqCounter == 0 && m.irqEnabled {
		m.irq = true
	}
}

func (m *MMC3) IRQ() bool {
	return m.irq
}

// dotsBeforeIRQ returns how many dots the PPU can run before the IRQ might
// be raised. When it's disabled, or already raised, it can't change until
// the CPU writes to the mapper. Otherwise it's raised on a counter clock,
// which can come as soon as the next dot, and then no sooner than
// a12LowDots after the one before, because of the MMC3's filter.
func (m *MMC3) dotsBeforeIRQ() uint64 {
	if !m.irqEnabled || m.irq {
		return math.MaxUint32
	}
	clocks := uint64(m.irqCounter)
	if m.irqCounter == 0 || m.irqReload {
		// the next clock reloads the counter, then it counts down
		clocks = uint64(m.irqLatch) + 1
	}
	return (clocks - 1) * a12LowDots
}
