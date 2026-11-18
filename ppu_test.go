package nes

import (
	"strings"
	"testing"
)

// newTestPPU returns a PPU on an NROM cartridge with 8KB of CHR RAM.
func newTestPPU(mirroring Mirroring) *PPU {
	mapper, err := NewNROM(&ROM{PRGData: make([]byte, 0x4000), Mirroring: mirroring})
	if err != nil {
		panic(err)
	}
	return NewPPU(mapper)
}

func setPPUAddress(p *PPU, address uint16) {
	p.WriteRegister(0x2006, byte(address>>8))
	p.WriteRegister(0x2006, byte(address))
}

func TestPPUDataReadsAreBuffered(t *testing.T) {
	p := newTestPPU(Horizontal)
	setPPUAddress(p, 0x2000)
	p.WriteRegister(0x2007, 0x11)
	p.WriteRegister(0x2007, 0x22)

	setPPUAddress(p, 0x2000)
	if value := p.ReadRegister(0x2007); value != 0x00 {
		t.Error("first read should return the stale buffer, got", value)
	}
	if value := p.ReadRegister(0x2007); value != 0x11 {
		t.Error("second read should return $2000, got", value)
	}
	if value := p.ReadRegister(0x2007); value != 0x22 {
		t.Error("third read should return $2001, got", value)
	}
}

func TestPPUDataIncrementBy32(t *testing.T) {
	p := newTestPPU(Horizontal)
	p.WriteRegister(0x2000, ctrlIncrement32)
	setPPUAddress(p, 0x2000)
	p.WriteRegister(0x2007, 0x11)
	p.WriteRegister(0x2007, 0x22)

	if value := p.read(0x2020); value != 0x22 {
		t.Error("did not increment address by 32, got", value)
	}
}

func TestPPUPaletteReadsAreNotBuffered(t *testing.T) {
	p := newTestPPU(Horizontal)
	setPPUAddress(p, 0x3F01)
	p.WriteRegister(0x2007, 0x2A)

	setPPUAddress(p, 0x3F01)
	if value := p.ReadRegister(0x2007); value != 0x2A {
		t.Error("palette read should not be buffered, got", value)
	}
}

func TestPPUPaletteMirrors(t *testing.T) {
	p := newTestPPU(Horizontal)
	p.write(0x3F10, 0x05)
	p.write(0x3F24, 0x06)

	if value := p.read(0x3F00); value != 0x05 {
		t.Error("$3F10 should mirror $3F00, got", value)
	}
	if value := p.read(0x3F04); value != 0x06 {
		t.Error("$3F24 should mirror $3F04, got", value)
	}
}

func TestPPUHorizontalMirroring(t *testing.T) {
	p := newTestPPU(Horizontal)
	p.write(0x2005, 0x01)
	p.write(0x2805, 0x02)

	if p.read(0x2405) != 0x01 || p.read(0x2C05) != 0x02 {
		t.Error("horizontal mirroring should map $2400 to $2000 and $2C00 to $2800")
	}
	if p.read(0x3005) != 0x01 {
		t.Error("$3000 should mirror $2000")
	}
}

func TestPPUVerticalMirroring(t *testing.T) {
	p := newTestPPU(Vertical)
	p.write(0x2005, 0x01)
	p.write(0x2405, 0x02)

	if p.read(0x2805) != 0x01 || p.read(0x2C05) != 0x02 {
		t.Error("vertical mirroring should map $2800 to $2000 and $2C00 to $2400")
	}
}

func TestPPUScrollWrites(t *testing.T) {
	p := newTestPPU(Horizontal)
	p.WriteRegister(0x2000, 0x02) // nametable 2
	p.WriteRegister(0x2005, 0x7D) // X = 15 tiles + 5 pixels
	p.WriteRegister(0x2005, 0x5E) // Y = 11 tiles + 6 pixels
	expected := uint16(6<<12 | 2<<10 | 11<<5 | 15)

	if p.t != expected || p.x != 5 {
		t.Errorf("expected t:%04X x:5, got t:%04X x:%d", expected, p.t, p.x)
	}
}

func TestPPUStatusReadClearsVBlankAndToggle(t *testing.T) {
	p := newTestPPU(Horizontal)
	p.status = statusVBlank | statusSprite0Hit
	p.WriteRegister(0x2006, 0x21) // leaves the write toggle set

	if value := p.ReadRegister(0x2002); value&0xE0 != statusVBlank|statusSprite0Hit {
		t.Errorf("did not return status flags, got %02X", value)
	}
	if p.status&statusVBlank != 0 {
		t.Error("reading status did not clear vblank")
	}
	if p.status&statusSprite0Hit == 0 {
		t.Error("reading status should not clear sprite 0 hit")
	}
	if p.w {
		t.Error("reading status did not reset the write toggle")
	}
}

func stepUntil(p *PPU, scanline, dot int) {
	for !(p.Scanline == scanline && p.Dot == dot) {
		p.Step()
	}
}

func TestPPUVBlankNMI(t *testing.T) {
	p := newTestPPU(Horizontal)
	p.WriteRegister(0x2000, ctrlNMIEnable)

	stepUntil(p, 241, 1)
	if p.NMILine() {
		t.Error("NMI line on before vblank")
	}

	p.Step()
	if p.status&statusVBlank == 0 || p.Frame != 1 {
		t.Error("did not start vblank at scanline 241")
	}
	if !p.NMILine() {
		t.Error("did not signal NMI at start of vblank")
	}

	p.ReadRegister(0x2002)
	if p.NMILine() {
		t.Error("reading PPUSTATUS clears vblank, which should turn off the NMI line")
	}

	stepUntil(p, 261, 2)
	if p.status&statusVBlank != 0 {
		t.Error("did not clear vblank on the pre-render line")
	}
}

func TestPPUEnablingNMIDuringVBlankSignalsNMI(t *testing.T) {
	p := newTestPPU(Horizontal)
	stepUntil(p, 241, 2)
	if p.NMILine() {
		t.Error("NMI line on while disabled")
	}

	p.WriteRegister(0x2000, ctrlNMIEnable)
	if !p.NMILine() {
		t.Error("enabling NMI during vblank should signal an NMI")
	}
}

func TestPPUNoNMIWhenDisabled(t *testing.T) {
	p := newTestPPU(Horizontal)
	stepUntil(p, 250, 0)

	if p.NMILine() {
		t.Error("NMI line on while disabled")
	}
}

// writeSolidTile fills a tile in pattern table 0 with color 3.
func writeSolidTile(p *PPU, tile byte) {
	for i := uint16(0); i < 16; i++ {
		p.write(uint16(tile)*16+i, 0xFF)
	}
}

func TestPPURendersBackgroundAndSprite0Hit(t *testing.T) {
	p := newTestPPU(Horizontal)
	writeSolidTile(p, 1)
	p.write(0x2000+2*32+3, 0x01)    // background tile at row 2, column 3
	p.write(0x3F00, 0x0F)           // backdrop
	p.write(0x3F03, 0x16)           // background palette 0, color 3
	p.write(0x3F13, 0x2A)           // sprite palette 0, color 3
	p.oam = [256]byte{15, 1, 0, 40} // sprite 0 at x=40, drawn from line 16
	p.WriteRegister(0x2001, maskShowBackground|maskShowSprites|maskShowBackgroundL|maskShowSpritesL)

	stepUntil(p, 241, 0)

	if pixel := p.FrameBuffer[16*ScreenWidth+24]; pixel != 0x16 {
		t.Errorf("expected background color $16 at (24, 16), got %02X", pixel)
	}
	if pixel := p.FrameBuffer[16*ScreenWidth+40]; pixel != 0x2A {
		t.Errorf("expected sprite color $2A at (40, 16), got %02X", pixel)
	}
	if pixel := p.FrameBuffer[0]; pixel != 0x0F {
		t.Errorf("expected backdrop color $0F at (0, 0), got %02X", pixel)
	}
	if p.status&statusSprite0Hit != 0 {
		t.Error("sprite 0 hit without overlapping background")
	}

	// move sprite 0 over the background tile
	p.oam[3] = 24
	p.Step()
	stepUntil(p, 241, 0)
	if p.status&statusSprite0Hit == 0 {
		t.Error("did not set sprite 0 hit")
	}
}

func TestPPUSpriteBehindBackground(t *testing.T) {
	p := newTestPPU(Horizontal)
	writeSolidTile(p, 1)
	p.write(0x2000, 0x01)
	p.write(0x3F03, 0x16)
	p.write(0x3F13, 0x2A)
	p.oam = [256]byte{0, 1, 0x20, 0} // priority bit: behind background
	p.WriteRegister(0x2001, maskShowBackground|maskShowSprites|maskShowBackgroundL|maskShowSpritesL)

	stepUntil(p, 241, 0)

	if pixel := p.FrameBuffer[1*ScreenWidth+0]; pixel != 0x16 {
		t.Errorf("background should cover a sprite behind it, got %02X", pixel)
	}
}

func TestOAMDMA(t *testing.T) {
	console := newTestConsole(t, 0xA9, 0x02, 0x8D, 0x14, 0x40, 0xEA) // LDA #$02, STA $4014, NOP
	for i := uint16(0); i < 256; i++ {
		console.Bus.Write(0x0200+i, byte(i))
	}

	console.Step()
	console.Step()
	start := console.CPU.Cycles
	console.Step()    // DMA halts the CPU on the NOP's first read
	console.syncPPU() // the PPU runs behind the CPU

	for i := 0; i < 256; i++ {
		expected := byte(i)
		if i%4 == 2 {
			expected &= 0xE3 // sprite attributes don't have bits 2-4
		}
		if console.PPU.oam[i] != expected {
			t.Fatalf("OAM[%d] = %02X, expected %02X", i, console.PPU.oam[i], expected)
		}
	}
	if cycles := console.CPU.Cycles - start - 2; cycles != 513 && cycles != 514 {
		t.Error("DMA should halt the CPU for 513 or 514 cycles, got", cycles)
	}
}

func TestControllerReadsButtonsInOrder(t *testing.T) {
	bus := NewBus(newTestNROM(0x4000))
	bus.Controller1.Buttons = ButtonA | ButtonStart | ButtonRight
	bus.Write(0x4016, 1)
	bus.Write(0x4016, 0)

	expected := []byte{1, 0, 0, 1, 0, 0, 0, 1, 1, 1}
	for i, bit := range expected {
		if value := bus.Read(0x4016) & 0x01; value != bit {
			t.Errorf("read %d: expected %d, got %d", i, bit, value)
		}
	}
}

func TestControllerStrobeRepeatsA(t *testing.T) {
	c := Controller{Buttons: ButtonA}
	c.Write(1)

	for i := 0; i < 3; i++ {
		if c.Read() != 1 {
			t.Error("strobe held should keep reporting A")
		}
	}
}

func TestCPUNMI(t *testing.T) {
	cpu := newTestCPU()
	cpu.PC = 0x1234
	cpu.BFlag = true
	cpu.CFlag = true
	cpu.Memory.Write(0xFFFA, 0x00)
	cpu.Memory.Write(0xFFFB, 0x80)
	cpu.needNMI = true
	cpu.interrupt()
	cycles := cpu.Cycles // before the test pops the stack

	if cpu.PC != 0x8000 {
		t.Errorf("did not jump to NMI vector, got %04X", cpu.PC)
	}
	if flags := cpu.stackPop(); flags != 0x21 {
		t.Errorf("expected flags $21 (B clear) on stack, got %02X", flags)
	}
	if pc := cpu.stackPop16(); pc != 0x1234 {
		t.Errorf("did not push PC, got %04X", pc)
	}
	if !cpu.IFlag || cycles != 7 {
		t.Error("did not set interrupt disable or take 7 cycles")
	}
}

func TestCPUReset(t *testing.T) {
	cpu := newTestCPU()
	cpu.Memory.Write(0xFFFC, 0x04)
	cpu.Memory.Write(0xFFFD, 0xC0)
	cpu.Reset()

	if cpu.PC != 0xC004 || cpu.SP != 0xFD || cpu.flagsToByte() != 0x24 || cpu.Cycles != 7 {
		t.Errorf("unexpected reset state: PC:%04X SP:%02X P:%02X cycles:%d",
			cpu.PC, cpu.SP, cpu.flagsToByte(), cpu.Cycles)
	}
}

// screenText reads a row of nestest's menu. Its font tiles are numbered by
// ASCII code, so the nametable holds the text directly.
func screenText(p *PPU, row int) string {
	var text strings.Builder
	for column := 0; column < 32; column++ {
		text.WriteByte(p.read(0x2000 + uint16(row*32+column)))
	}
	return strings.TrimSpace(text.String())
}

// TestNestestMenu runs nestest the way a person would: boot it, press Start
// on "Run all tests", and check that every test reports OK on screen.
func TestNestestMenu(t *testing.T) {
	rom, err := LoadROM("nestest.nes")
	if err != nil {
		t.Fatal(err)
	}
	console, err := NewConsole(rom)
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 60; i++ {
		console.StepFrame()
	}
	if text := screenText(console.PPU, 4); text != "* -- Run all tests" {
		t.Fatalf("menu did not appear, got %q", text)
	}

	console.Bus.Controller1.Buttons = ButtonStart
	for i := 0; i < 5; i++ {
		console.StepFrame()
	}
	console.Bus.Controller1.Buttons = 0
	for i := 0; i < 120; i++ {
		console.StepFrame()
	}

	// rows 4-17 are "Run all tests" and the 13 test groups
	for row := 4; row <= 17; row++ {
		if text := screenText(console.PPU, row); !strings.Contains(text, "OK") {
			t.Errorf("test did not pass: %q", text)
		}
	}

	// the text should actually be drawn, not just in the nametable
	backdrop := console.PPU.FrameBuffer[0]
	drawn := false
	for _, pixel := range console.PPU.FrameBuffer[4*8*ScreenWidth : 5*8*ScreenWidth] {
		if pixel != backdrop {
			drawn = true
			break
		}
	}
	if !drawn {
		t.Error("menu text was not rendered")
	}
}

// setPPUPosition moves the PPU to a dot. The PPU runs behind the CPU, so
// it's caught up first, and the console works out again how far behind it
// can run.
func setPPUPosition(console *Console, scanline, dot int) {
	console.syncPPU()
	console.PPU.Scanline = scanline
	console.PPU.Dot = dot
	console.ppuSafe = 0
}

// newTestConsole returns a console running the given program from $8000.
func newTestConsole(t *testing.T, program ...byte) *Console {
	prg := make([]byte, 0x4000)
	copy(prg, program)
	prg[0x3FFC] = 0x00 // reset vector: $8000
	prg[0x3FFD] = 0x80
	prg[0x3FFA] = 0x00 // NMI vector: $A000
	prg[0x3FFB] = 0xA0

	console, err := NewConsole(&ROM{PRGData: prg})
	if err != nil {
		t.Fatal(err)
	}
	return console
}

func TestConsoleRegisterReadSeesPPUMidInstruction(t *testing.T) {
	console := newTestConsole(t, 0xAD, 0x02, 0x20) // LDA $2002
	// vblank starts when the PPU processes dot 1 of scanline 241
	setPPUPosition(console, 241, 0)

	console.Step()
	console.syncPPU() // the PPU runs behind the CPU

	// LDA absolute reads on its 4th cycle, 11 dots after the instruction
	// starts (2 dots into the cycle), by which point vblank has begun
	if console.CPU.A&statusVBlank == 0 {
		t.Errorf("LDA $2002 should see vblank, got %02X", console.CPU.A)
	}
	if console.PPU.Dot != 12 {
		t.Error("PPU should end the instruction 12 dots later, at dot", console.PPU.Dot)
	}
}

func TestConsoleRegisterReadBeforeVBlank(t *testing.T) {
	console := newTestConsole(t, 0xAD, 0x02, 0x20, 0xEA) // LDA $2002, NOP
	// the read happens 11 dots in, two dots before vblank starts
	setPPUPosition(console, 240, 330)

	console.Step()

	if console.CPU.A&statusVBlank != 0 {
		t.Errorf("LDA $2002 should not see vblank yet, got %02X", console.CPU.A)
	}
	console.Step()
	console.syncPPU() // the PPU runs behind the CPU
	if console.PPU.status&statusVBlank == 0 {
		t.Error("vblank should start after the read")
	}
}

func TestConsoleStatusReadJustBeforeVBlankSuppressesIt(t *testing.T) {
	console := newTestConsole(t, 0xAD, 0x02, 0x20, 0xEA) // LDA $2002, NOP
	console.PPU.WriteRegister(0x2000, ctrlNMIEnable)
	// the read happens on the dot just before vblank starts
	setPPUPosition(console, 240, 331)

	console.Step()
	console.Step()
	console.syncPPU() // the PPU runs behind the CPU

	if console.PPU.status&statusVBlank != 0 {
		t.Error("reading PPUSTATUS just before vblank should keep it from starting")
	}
	if console.CPU.PC == 0xA000 {
		t.Error("no NMI should happen when vblank is suppressed")
	}
}

func TestConsoleNMIBeforeRegisterWriteDisablesIt(t *testing.T) {
	// LDA #$00, STA $2000: disables NMI on the STA's 4th cycle
	console := newTestConsole(t, 0xA9, 0x00, 0x8D, 0x00, 0x20)
	console.Step()
	console.PPU.WriteRegister(0x2000, ctrlNMIEnable)
	// vblank starts during the STA's first cycle
	setPPUPosition(console, 241, 0)

	console.Step()
	console.syncPPU() // the PPU runs behind the CPU

	if console.PPU.ctrl&ctrlNMIEnable != 0 {
		t.Error("STA $2000 did not disable NMI")
	}
	if console.CPU.PC != 0xA000 {
		t.Errorf("NMI should be taken after the STA, PC at %04X", console.CPU.PC)
	}
}

func TestConsoleNMIOnLastCycleWaitsAnInstruction(t *testing.T) {
	// NOP, NOP
	console := newTestConsole(t, 0xEA, 0xEA)
	console.PPU.WriteRegister(0x2000, ctrlNMIEnable)
	// the first NOP's second (last) cycle runs dots 1-3 of scanline 241,
	// so vblank starts during it
	setPPUPosition(console, 240, 339)

	console.Step()
	if console.CPU.PC != 0x8001 {
		t.Fatalf("NMI on the last cycle should wait for the next instruction, PC at %04X", console.CPU.PC)
	}
	console.Step()
	if console.CPU.PC != 0xA000 {
		t.Errorf("NMI should be taken after the next instruction, PC at %04X", console.CPU.PC)
	}
}
