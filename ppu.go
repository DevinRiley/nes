package nes

const (
	ScreenWidth  = 256
	ScreenHeight = 240
)

// PPUCTRL ($2000) bits
const (
	ctrlIncrement32      = 0x04 // VRAM address increment per $2007 access: 0: 1, 1: 32
	ctrlSpriteTable      = 0x08 // 8x8 sprite pattern table: 0: $0000, 1: $1000
	ctrlBackgroundTable  = 0x10 // background pattern table: 0: $0000, 1: $1000
	ctrlSpriteSize8x16   = 0x20 // sprite size: 0: 8x8, 1: 8x16
	ctrlNMIEnable        = 0x80 // generate an NMI at the start of vblank
	maskGrayscale        = 0x01
	maskShowBackgroundL  = 0x02 // show background in the leftmost 8 pixels
	maskShowSpritesL     = 0x04 // show sprites in the leftmost 8 pixels
	maskShowBackground   = 0x08
	maskShowSprites      = 0x10
	statusSpriteOverflow = 0x20
	statusSprite0Hit     = 0x40
	statusVBlank         = 0x80
)

// PPU is the NES picture processing unit (2C02). It runs 341 dots per
// scanline and 262 scanlines per frame: 240 visible lines, a post-render
// line, 20 lines of vblank, and a pre-render line.
//
// It renders a dot at a time, fetching from memory on the same schedule as
// hardware, so changes to its registers in the middle of a scanline take
// effect where they would on a real NES.
//
// See: https://www.nesdev.org/wiki/PPU
type PPU struct {
	ppuState

	cartridge *cartridge // the mapper's memory, for reading
	// the mapper, if it watches the PPU's address bus
	busWatcher ppuBusWatcher

	// The picture the PPU draws. Each pixel is an index into the NES's 64
	// color palette. It isn't part of ppuState, since it's only output,
	// like the audio: it doesn't affect what the game does, and the next
	// frame draws over all of it.
	FrameBuffer [ScreenWidth * ScreenHeight]byte

	// headless skips drawing pixels into the frame buffer, but the PPU
	// still works out whether they're opaque, for sprite 0 hits
	headless bool

	// stepOnly makes RunTo only use Step, for testing its faster ways of
	// running against it
	stepOnly bool
}

// ppuState is everything about the PPU that changes as it runs. Like
// cpuState, it can be saved by copying it.
type ppuState struct {
	// Registers
	ctrl    byte
	mask    byte
	status  byte
	oamAddr byte

	// Internal "loopy" registers that hold the scroll position and the VRAM
	// address, laid out as yyy NN YYYYY XXXXX (fine Y, nametable, coarse Y,
	// coarse X). See: https://www.nesdev.org/wiki/PPU_scrolling
	v uint16 // current VRAM address
	t uint16 // temporary VRAM address, the scroll position for the next frame
	x byte   // fine X scroll (0-7)
	w bool   // write toggle shared by $2005 and $2006

	readBuffer byte // $2007 reads are delayed by one read

	// The open bus latch holds the last value on the PPU's data bus, and
	// when each bit was last refreshed with a 1, in dots
	openBus          byte
	openBusRefreshed [8]uint64
	dots             uint64

	nametables [0x800]byte
	palette    [32]byte
	oam        [256]byte

	Scanline int
	Dot      int
	Frame    uint64 // incremented when a frame finishes rendering
	oddFrame bool

	nmiLine        bool // vblank && NMI enabled
	suppressVBlank bool // PPUSTATUS was read just before vblank started

	// The background pipeline: the bytes of the tile being fetched, and the
	// pixels of the tile being drawn and the next one, 4 bits each
	nametableByte byte
	attributeBits byte
	patternLo     byte
	patternHi     byte
	tileData      uint64

	// The sprites found for the next scanline, and the dot to set the
	// sprite overflow flag on, if there are too many
	secondaryOAM    [32]byte
	secondaryIsZero [8]bool
	secondaryCount  int
	overflowDot     int

	// The sprites on the current scanline, found on the line before and
	// drawn into a line of pixels as their patterns are fetched: 0 where
	// there's no sprite, otherwise 4 bits of palette and color, and the
	// spriteBehind and spriteZero flags
	spriteCount int
	spriteLine  [ScreenWidth]byte

	spritePatternLo byte // the low byte of the sprite being fetched
}

func NewPPU(mapper Mapper) *PPU {
	p := &PPU{cartridge: mapper.memory()}
	p.overflowDot = -1
	p.busWatcher, _ = mapper.(ppuBusWatcher)
	return p
}

// ReadRegister reads one of the registers at $2000-$2007, which are
// mirrored every 8 bytes up to $3FFF.
func (p *PPU) ReadRegister(address uint16) byte {
	switch address & 0x0007 {
	case 2: // PPUSTATUS
		// Reading just before vblank starts means it won't start this frame
		if p.Scanline == 241 && p.Dot == 1 {
			p.suppressVBlank = true
		}
		// The low 5 bits are open bus. Reading clears vblank and the write toggle
		value := p.refreshOpenBus(p.status, 0xE0)
		p.status &^= statusVBlank
		p.w = false
		p.updateNMI()
		return value
	case 4: // OAMDATA
		return p.refreshOpenBus(p.oam[p.oamAddr], 0xFF)
	case 7: // PPUDATA
		address := p.v & 0x3FFF
		var value byte
		if address >= 0x3F00 {
			// Palette reads are not buffered, but the buffer is filled with
			// the nametable byte "underneath" the palette. Palette entries
			// are 6 bits, and the top 2 are open bus.
			value = p.refreshOpenBus(p.read(address), 0x3F)
			p.readBuffer = p.read(address - 0x1000)
		} else {
			value = p.refreshOpenBus(p.readBuffer, 0xFF)
			p.readBuffer = p.read(address)
		}
		p.incrementAddress()
		return value
	default:
		// The other registers are write only
		return p.decayedOpenBus()
	}
}

// openBusDecayDots is how long a bit of the open bus latch holds a 1
// without being refreshed: about 600 milliseconds.
const openBusDecayDots = 3200000

// refreshOpenBus puts the bits of value in mask on the PPU's data bus and
// returns them, with the other bits from the open bus latch.
func (p *PPU) refreshOpenBus(value, mask byte) byte {
	p.openBus = p.decayedOpenBus()&^mask | value&mask
	for bit := 0; bit < 8; bit++ {
		if mask&value&(1<<bit) != 0 {
			p.openBusRefreshed[bit] = p.dots
		}
	}
	return p.openBus
}

// decayedOpenBus returns the open bus latch, the last value on the PPU's
// data bus. Each bit decays to 0 if it isn't refreshed with a 1.
// See: https://www.nesdev.org/wiki/Open_bus_behavior#PPU_open_bus
func (p *PPU) decayedOpenBus() byte {
	for bit := 0; bit < 8; bit++ {
		if p.dots-p.openBusRefreshed[bit] > openBusDecayDots {
			p.openBus &^= 1 << bit
		}
	}
	return p.openBus
}

// WriteRegister writes one of the registers at $2000-$2007, which are
// mirrored every 8 bytes up to $3FFF.
func (p *PPU) WriteRegister(address uint16, value byte) {
	p.refreshOpenBus(value, 0xFF)

	switch address & 0x0007 {
	case 0: // PPUCTRL
		p.ctrl = value
		// nametable select goes into t: ....NN.. ........
		p.t = (p.t &^ 0x0C00) | (uint16(value&0x03) << 10)
		p.updateNMI()
	case 1: // PPUMASK
		p.mask = value
	case 3: // OAMADDR
		p.oamAddr = value
	case 4: // OAMDATA
		p.WriteOAM(value)
	case 5: // PPUSCROLL
		if !p.w {
			// first write: coarse X and fine X
			p.t = (p.t &^ 0x001F) | uint16(value>>3)
			p.x = value & 0x07
		} else {
			// second write: coarse Y and fine Y
			p.t = (p.t &^ 0x73E0) | (uint16(value&0x07) << 12) | (uint16(value>>3) << 5)
		}
		p.w = !p.w
	case 6: // PPUADDR
		if !p.w {
			// first write: high 6 bits (bit 14 is cleared)
			p.t = (p.t & 0x00FF) | (uint16(value&0x3F) << 8)
		} else {
			// second write: low byte, then t is copied to v
			p.t = (p.t & 0xFF00) | uint16(value)
			p.v = p.t
			p.watchBus(p.v)
		}
		p.w = !p.w
	case 7: // PPUDATA
		p.write(p.v&0x3FFF, value)
		p.incrementAddress()
	}
}

// WriteOAM writes to sprite memory at OAMADDR and increments it, which is
// what both $2004 and OAM DMA do.
func (p *PPU) WriteOAM(value byte) {
	// bits 2-4 of a sprite's attributes don't exist, and read back as 0
	if p.oamAddr&0x03 == 2 {
		value &= 0xE3
	}
	p.oam[p.oamAddr] = value
	p.oamAddr++
}

// NMILine reports whether the PPU is asserting the CPU's NMI line, which it
// does during vblank when NMI is enabled. The CPU triggers an NMI when the
// line turns on.
func (p *PPU) NMILine() bool {
	return p.nmiLine
}

func (p *PPU) updateNMI() {
	p.nmiLine = p.status&statusVBlank != 0 && p.ctrl&ctrlNMIEnable != 0
}

func (p *PPU) incrementAddress() {
	if p.ctrl&ctrlIncrement32 != 0 {
		p.v += 32
	} else {
		p.v += 1
	}
	p.watchBus(p.v)
}

// PPU memory map:
//
//	$0000-$1FFF  pattern tables (cartridge CHR ROM or RAM)
//	$2000-$2FFF  nametables, mirrored according to the cartridge
//	$3000-$3EFF  mirror of $2000-$2EFF
//	$3F00-$3F1F  palette RAM
//	$3F20-$3FFF  mirrors of $3F00-$3F1F
func (p *PPU) read(address uint16) byte {
	address &= 0x3FFF
	switch {
	case address < 0x2000:
		return p.cartridge.PPURead(address)
	case address < 0x3F00:
		return p.nametables[p.nametableIndex(address)]
	default:
		return p.palette[paletteIndex(address)]
	}
}

func (p *PPU) write(address uint16, value byte) {
	address &= 0x3FFF
	switch {
	case address < 0x2000:
		p.cartridge.PPUWrite(address, value)
	case address < 0x3F00:
		p.nametables[p.nametableIndex(address)] = value
	default:
		p.palette[paletteIndex(address)] = value
	}
}

// nametableIndex maps one of the four logical nametables onto the PPU's
// 2KB of nametable RAM.
func (p *PPU) nametableIndex(address uint16) uint16 {
	address = (address - 0x2000) & 0x0FFF
	table := address / 0x0400
	offset := address & 0x03FF

	switch p.cartridge.mirroring {
	case Horizontal:
		table = table / 2
	case Vertical:
		table = table % 2
	case SingleScreenLower:
		table = 0
	case SingleScreenUpper:
		table = 1
	}

	return table*0x0400 + offset
}

// paletteIndex handles the palette RAM mirrors. $3F10, $3F14, $3F18 and
// $3F1C are mirrors of $3F00, $3F04, $3F08 and $3F0C.
func paletteIndex(address uint16) uint16 {
	index := address & 0x1F
	if index >= 0x10 && index&0x03 == 0 {
		index -= 0x10
	}
	return index
}

func (p *PPU) renderingEnabled() bool {
	return p.mask&(maskShowBackground|maskShowSprites) != 0
}

// RunTo runs the PPU until it's run a number of dots in all, since it was
// turned on. It runs the dots that make up most of its work faster than
// Step can, which works out what to do one dot at a time: the dots of the
// visible lines that draw pixels and fetch tiles, a tile at a time, and the
// lines where nothing happens, all at once.
func (p *PPU) RunTo(dots uint64) {
	if p.stepOnly {
		for p.dots < dots {
			p.Step()
		}
		return
	}
	for p.dots < dots {
		left := dots - p.dots
		visible := p.Scanline < ScreenHeight
		fetching := (visible || p.Scanline == 261) && p.renderingEnabled()
		switch {
		case fetching && left >= 8 && p.Dot&7 == 1 && (p.Dot <= ScreenWidth || p.Dot == 321 || p.Dot == 329):
			p.runTile(visible && p.Dot <= ScreenWidth)
		case fetching && left >= 64 && p.Dot == 257:
			p.runSprites(visible)
		case !visible && p.Scanline < 261:
			p.runIdle(left)
		default:
			p.Step()
		}
	}
}

// runTile runs the 8 dots of a rendering line that fetch a tile, and on a
// visible line, draw a tile's worth of pixels. It does what Step does for
// each of them, without working out which dot it's on.
func (p *PPU) runTile(draw bool) {
	start := p.Dot
	if draw {
		p.renderTile(start - 1)
	}

	// what fetchTile does over the 8 dots, at the same dots
	first := p.dots
	p.tileData <<= 32
	p.nametableByte = p.fetchNametable(0x2000 | p.v&0x0FFF)
	p.dots = first + 2
	attribute := p.fetchNametable(0x23C0 | p.v&0x0C00 | (p.v>>4)&0x38 | (p.v>>2)&0x07)
	p.attributeBits = (attribute >> ((p.v>>4)&0x04 | p.v&0x02)) & 0x03
	p.dots = first + 4
	p.patternLo = p.fetchPattern(p.backgroundAddress())
	p.dots = first + 6
	p.patternHi = p.fetchPattern(p.backgroundAddress() + 8)
	p.storeTile()
	p.v = incrementX(p.v)
	p.dots = first + 8
	p.Dot = start + 8

	// what Step does after fetching at those dots
	visible := p.Scanline < ScreenHeight
	switch {
	case !visible && start == 1:
		p.status &^= statusVBlank | statusSprite0Hit | statusSpriteOverflow
		p.updateNMI()
	case visible && start == 65:
		p.evaluateSprites()
	case visible && p.overflowDot >= start && p.overflowDot < start+8:
		p.status |= statusSpriteOverflow
	}
	if start == 249 {
		p.incrementY()
	}
}

// renderTile draws the 8 pixels from x on the current line, with rendering
// on. It's what renderPixelAt does for each, with what doesn't change
// between them worked out once.
func (p *PPU) renderTile(x int) {
	showBackground := p.mask&maskShowBackground != 0
	showSprites := p.mask&maskShowSprites != 0
	if x == 0 {
		// the left 8 pixels can be hidden
		showBackground = showBackground && p.mask&maskShowBackgroundL != 0
		showSprites = showSprites && p.mask&maskShowSpritesL != 0
	}
	colorMask := byte(0x3F)
	if p.mask&maskGrayscale != 0 {
		colorMask = 0x30
	}
	shift := 32 + (7-uint(p.x))*4
	line := p.FrameBuffer[p.Scanline*ScreenWidth+x : p.Scanline*ScreenWidth+x+8]

	for i := 0; i < 8; i++ {
		var background, sprite byte
		if showBackground {
			// the tile data shifts along a pixel a dot
			background = byte(p.tileData<<(4*uint(i))>>shift) & 0x0F
		}
		if showSprites {
			sprite = p.spriteLine[x+i]
		}

		bgOpaque := background&0x03 != 0
		spOpaque := sprite&0x03 != 0
		if bgOpaque && spOpaque && sprite&spriteZero != 0 && x+i != 255 {
			p.status |= statusSprite0Hit
		}
		if p.headless {
			continue
		}

		// palette indexes, which for opaque pixels never need mirroring
		var index byte
		switch {
		case spOpaque && (sprite&spriteBehind == 0 || !bgOpaque):
			index = 0x10 | sprite&0x0F
		case bgOpaque:
			index = background
		}
		line[i] = p.palette[index] & colorMask
	}
}

// runSprites runs dots 257-320 of a rendering line, which fetch the next
// line's sprites. It does what Step does for each of them, at the same
// dots: for each of 8 sprites, two nametable fetches, which are thrown
// away, then the sprite's pattern.
func (p *PPU) runSprites(visible bool) {
	first := p.dots
	p.spriteCount = 0
	if visible {
		p.spriteCount = p.secondaryCount
	}
	p.spriteLine = [ScreenWidth]byte{}

	var lo byte
	for slot := 0; slot < 8; slot++ {
		if slot == 3 && !visible {
			// from dot 280 on the pre-render line
			p.copyVertical()
		}
		sprite := emptySprite[:]
		row := 0
		if slot < p.spriteCount {
			sprite = p.secondaryOAM[slot*4 : slot*4+4]
			row = p.Scanline - int(sprite[0])
		}
		tile, attributes := sprite[1], sprite[2]

		p.dots = first + uint64(slot*8)
		p.fetchNametable(0x2000 | p.v&0x0FFF)
		if slot == 0 {
			p.copyHorizontal()
		}
		p.dots += 2
		p.fetchNametable(0x2000 | p.v&0x0FFF)
		p.dots += 2
		lo = p.fetchPattern(p.spriteAddress(tile, attributes, row))
		p.dots += 2
		hi := p.fetchPattern(p.spriteAddress(tile, attributes, row) + 8)
		if slot < p.spriteCount {
			p.drawSprite(slot, sprite[3], attributes, lo, hi)
		}
	}
	p.spritePatternLo = lo
	p.dots = first + 64
	p.Dot = 321
}

// runIdle runs up to dots dots of the post-render and vblank lines, where
// nothing happens apart from vblank starting at dot 1 of line 241. It
// stops there, and at the end of vblank.
func (p *PPU) runIdle(dots uint64) {
	position := p.Scanline*341 + p.Dot
	next := 241*341 + 1
	if position > next {
		next = 261 * 341
	}
	steps := next - position
	if steps == 0 {
		p.Step()
		return
	}
	if uint64(steps) > dots {
		steps = int(dots)
	}
	position += steps
	p.Scanline, p.Dot = position/341, position%341
	p.dots += uint64(steps)
}

// The dots in a frame, not counting the one odd frames skip
const frameDots = 262 * 341

// safeUntil returns the last dot the PPU can run to, from where it is,
// before its NMI line could change by itself, which is only when vblank
// starts and ends. It's a dot early, in case the frame is an odd one that
// skips a dot.
func (p *PPU) safeUntil() uint64 {
	position := p.Scanline*341 + p.Dot
	steps := frameDots
	for _, event := range [...]int{241*341 + 1, 261*341 + 1} {
		// the steps it takes to run the event's dot
		if n := (event-position+frameDots)%frameDots + 1; n < steps {
			steps = n
		}
	}
	if steps < 2 {
		return p.dots
	}
	return p.dots + uint64(steps) - 2
}

// Step advances the PPU by one dot. The CPU clock is a third of the PPU's,
// so the PPU steps 3 times per CPU cycle.
func (p *PPU) Step() {
	rendering := p.renderingEnabled()
	visible := p.Scanline < ScreenHeight
	preRender := p.Scanline == 261

	if visible && p.Dot >= 1 && p.Dot <= ScreenWidth {
		p.renderPixel(rendering)
	}
	if rendering && (visible || preRender) {
		p.fetch(visible)
	}

	switch {
	case p.Scanline == 241 && p.Dot == 1:
		// unless a PPUSTATUS read on the dot before suppressed it
		if !p.suppressVBlank {
			p.status |= statusVBlank
		}
		p.suppressVBlank = false
		p.Frame++
		p.updateNMI()
	case preRender && p.Dot == 1:
		p.status &^= statusVBlank | statusSprite0Hit | statusSpriteOverflow
		p.updateNMI()
	}

	p.dots++
	p.Dot++
	// With rendering enabled, odd frames are one dot shorter: the pre-render
	// line goes straight from dot 338 to dot 340
	if preRender && p.Dot == 339 && p.oddFrame && p.renderingEnabled() {
		p.Dot++
	}
	if p.Dot > 340 {
		p.Dot = 0
		p.Scanline++
		if p.Scanline > 261 {
			p.Scanline = 0
			p.oddFrame = !p.oddFrame
		}
	}
}

// fetch does the memory accesses and scroll updates of one dot of a
// rendering scanline. The background is fetched a tile ahead, 8 dots per
// tile: the nametable byte, the attribute byte, then the two bytes of the
// tile's row in the pattern table. The first two tiles of a line are
// fetched at the end of the line before.
// See: https://www.nesdev.org/wiki/PPU_rendering
func (p *PPU) fetch(visible bool) {
	dot := p.Dot
	switch {
	case dot == 0:
		// idle
	case dot <= 256:
		p.fetchTile(dot)
		if visible {
			if dot == 65 {
				p.evaluateSprites()
			} else if dot == p.overflowDot {
				p.status |= statusSpriteOverflow
			}
		}
		if dot == 256 {
			p.incrementY()
		}
	case dot <= 320:
		p.fetchSprites(visible)
		if dot == 257 {
			p.copyHorizontal()
		} else if !visible && dot >= 280 && dot <= 304 {
			p.copyVertical()
		}
	case dot <= 336:
		p.fetchTile(dot)
	}
}

// fetchTile does one dot of fetching the next background tile.
func (p *PPU) fetchTile(dot int) {
	p.tileData <<= 4
	switch dot % 8 {
	case 1:
		p.nametableByte = p.fetchNametable(0x2000 | p.v&0x0FFF)
	case 3:
		// Each attribute byte holds the palettes for a 4x4 tile area, two
		// bits for each 2x2 tile quadrant
		attribute := p.fetchNametable(0x23C0 | p.v&0x0C00 | (p.v>>4)&0x38 | (p.v>>2)&0x07)
		shift := (p.v>>4)&0x04 | p.v&0x02
		p.attributeBits = (attribute >> shift) & 0x03
	case 5:
		p.patternLo = p.fetchPattern(p.backgroundAddress())
	case 7:
		p.patternHi = p.fetchPattern(p.backgroundAddress() + 8)
	case 0:
		p.storeTile()
		p.v = incrementX(p.v)
	}
}

// fetchNametable and fetchPattern read PPU memory for rendering, letting
// the mapper see the address.
func (p *PPU) fetchNametable(address uint16) byte {
	p.watchBus(address)
	return p.nametables[p.nametableIndex(address)]
}

func (p *PPU) fetchPattern(address uint16) byte {
	p.watchBus(address)
	return p.cartridge.PPURead(address)
}

// watchBus tells the mapper, if it watches the PPU's address bus, about an
// address that's on it.
func (p *PPU) watchBus(address uint16) {
	if p.busWatcher != nil {
		p.busWatcher.PPUBus(address, p.dots)
	}
}

func (p *PPU) backgroundAddress() uint16 {
	table := uint16(0x0000)
	if p.ctrl&ctrlBackgroundTable != 0 {
		table = 0x1000
	}
	fineY := (p.v >> 12) & 0x07
	return table + uint16(p.nametableByte)*16 + fineY
}

// storeTile puts the fetched tile into the low 32 bits of tileData, 4 bits
// per pixel (2 for the palette, 2 for the color), behind the tile that's
// being drawn.
func (p *PPU) storeTile() {
	var data uint32
	for bit := 7; bit >= 0; bit-- {
		color := (p.patternLo>>bit)&0x01 | ((p.patternHi>>bit)&0x01)<<1
		data = data<<4 | uint32(p.attributeBits<<2|color)
	}
	p.tileData |= uint64(data)
}

// incrementX moves v to the next tile, wrapping into the horizontally
// adjacent nametable.
func incrementX(v uint16) uint16 {
	if v&0x001F == 31 {
		return (v &^ 0x001F) ^ 0x0400
	}
	return v + 1
}

// incrementY moves v down one pixel, wrapping into the vertically adjacent
// nametable after row 29 (the last row of tiles).
func (p *PPU) incrementY() {
	if p.v&0x7000 != 0x7000 {
		p.v += 0x1000
		return
	}

	p.v &^= 0x7000
	coarseY := (p.v & 0x03E0) >> 5
	switch coarseY {
	case 29:
		coarseY = 0
		p.v ^= 0x0800
	case 31:
		// rows 30 and 31 are attribute data, and wrap without switching
		// nametables
		coarseY = 0
	default:
		coarseY++
	}
	p.v = (p.v &^ 0x03E0) | (coarseY << 5)
}

func (p *PPU) copyHorizontal() {
	p.v = (p.v &^ 0x041F) | (p.t & 0x041F)
}

func (p *PPU) copyVertical() {
	p.v = (p.v &^ 0x7BE0) | (p.t & 0x7BE0)
}

// renderPixel draws the pixel for the current dot.
func (p *PPU) renderPixel(rendering bool) {
	x := p.Dot - 1

	if !rendering {
		if p.headless {
			return
		}
		// The backdrop color, unless v points into the palette, in which
		// case the PPU shows that color
		address := uint16(0x3F00)
		if p.v&0x3F00 == 0x3F00 {
			address = p.v
		}
		p.FrameBuffer[p.Scanline*ScreenWidth+x] = p.outputColor(address)
		return
	}
	p.renderPixelAt(x, p.tileData)
}

// renderPixelAt draws the pixel at x on the current line, with rendering
// on, from the tile data as it is at that dot.
func (p *PPU) renderPixelAt(x int, tileData uint64) {
	var background byte
	if p.mask&maskShowBackground != 0 && (x >= 8 || p.mask&maskShowBackgroundL != 0) {
		background = byte(tileData>>(32+(7-uint(p.x))*4)) & 0x0F
	}
	var sprite byte
	if p.mask&maskShowSprites != 0 && (x >= 8 || p.mask&maskShowSpritesL != 0) {
		sprite = p.spriteLine[x]
	}

	bgOpaque := background&0x03 != 0
	spOpaque := sprite&0x03 != 0

	// Sprite 0 hit: an opaque sprite 0 pixel overlaps an opaque background
	// pixel. It never happens at x=255.
	if bgOpaque && spOpaque && sprite&spriteZero != 0 && x != 255 {
		p.status |= statusSprite0Hit
	}
	if p.headless {
		return
	}

	var address uint16
	switch {
	case spOpaque && (sprite&spriteBehind == 0 || !bgOpaque):
		address = 0x3F10 | uint16(sprite&0x0F)
	case bgOpaque:
		address = 0x3F00 | uint16(background)
	default:
		address = 0x3F00
	}
	p.FrameBuffer[p.Scanline*ScreenWidth+x] = p.outputColor(address)
}

// outputColor looks up a palette entry, applying the grayscale bit.
func (p *PPU) outputColor(address uint16) byte {
	color := p.palette[paletteIndex(address)] & 0x3F
	if p.mask&maskGrayscale != 0 {
		color &= 0x30
	}
	return color
}

// Flags for pixels in spriteLine
const (
	spriteBehind = 0x10 // drawn behind the background
	spriteZero   = 0x20 // from sprite 0
)

// evaluateSprites finds the first 8 sprites on the next scanline and
// copies them to secondary OAM. Sprites are drawn one line below their Y
// coordinate. On hardware this takes dots 65-256: 2 dots to check each
// sprite's Y coordinate, plus 6 to copy the rest of a sprite that's in
// range. It's done all at once here, at dot 65, but the overflow flag is
// still set on the dot hardware would set it.
//
// Once 8 sprites are found, a hardware bug makes the PPU look at the wrong
// byte of each of the following sprites as its Y coordinate, so the
// overflow flag is unreliable, and games don't depend on it.
// See: https://www.nesdev.org/wiki/PPU_sprite_evaluation
func (p *PPU) evaluateSprites() {
	inRange := func(y byte) bool {
		row := p.Scanline - int(y)
		return row >= 0 && row < p.spriteHeight()
	}

	p.overflowDot = -1
	count := 0
	dot := 65
	n, m := 0, 0
	for n < 64 {
		if count < 8 {
			sprite := p.oam[n*4 : n*4+4]
			if inRange(sprite[0]) {
				copy(p.secondaryOAM[count*4:], sprite)
				p.secondaryIsZero[count] = n == 0
				count++
				dot += 6
			}
			dot += 2
			n++
			continue
		}

		if inRange(p.oam[n*4+m]) {
			p.overflowDot = dot
			break
		}
		// the bug: m should stay 0, but it's incremented along with n
		n++
		m = (m + 1) & 0x03
		dot += 2
	}
	p.secondaryCount = count
}

func (p *PPU) spriteHeight() int {
	if p.ctrl&ctrlSpriteSize8x16 != 0 {
		return 16
	}
	return 8
}

// fetchSprites does one dot of fetching the next line's sprite patterns,
// which takes 8 dots per sprite during dots 257-320: two nametable fetches
// whose results are thrown away, then the pattern. With fewer than 8
// sprites, the rest of the slots fetch tile $FF, which mappers that watch
// the bus can see.
func (p *PPU) fetchSprites(visible bool) {
	if p.Dot == 257 {
		// sprites aren't evaluated on the pre-render line, so there are
		// none on the first line
		p.spriteCount = 0
		if visible {
			p.spriteCount = p.secondaryCount
		}
		p.spriteLine = [ScreenWidth]byte{}
	}

	step := (p.Dot - 257) % 8
	if step&0x01 != 0 {
		return // each fetch takes 2 dots
	}
	slot := (p.Dot - 257) / 8
	sprite := emptySprite[:]
	if slot < p.spriteCount {
		sprite = p.secondaryOAM[slot*4 : slot*4+4]
	}
	tile, attributes := sprite[1], sprite[2]
	row := p.Scanline - int(sprite[0])
	if slot >= p.spriteCount {
		row = 0
	}

	switch step {
	case 0, 2:
		p.fetchNametable(0x2000 | p.v&0x0FFF)
	case 4:
		p.spritePatternLo = p.fetchPattern(p.spriteAddress(tile, attributes, row))
	case 6:
		hi := p.fetchPattern(p.spriteAddress(tile, attributes, row) + 8)
		if slot < p.spriteCount {
			p.drawSprite(slot, sprite[3], attributes, p.spritePatternLo, hi)
		}
	}
}

// drawSprite draws a row of a sprite into the sprite line, where no sprite
// earlier in OAM, which has priority, is already drawn.
func (p *PPU) drawSprite(slot int, x, attributes, lo, hi byte) {
	pixels := spritePixels(lo, hi, attributes)
	var flags byte
	if attributes&0x20 != 0 {
		flags |= spriteBehind
	}
	if p.secondaryIsZero[slot] {
		flags |= spriteZero
	}

	for i := 0; i < 8 && int(x)+i < ScreenWidth; i++ {
		pixel := byte(pixels>>((7-uint(i))*4)) & 0x0F
		if pixel&0x03 != 0 && p.spriteLine[int(x)+i] == 0 {
			p.spriteLine[int(x)+i] = pixel | flags
		}
	}
}

// emptySprite is what an empty slot of secondary OAM holds, which the PPU
// fetches tile $FF for.
var emptySprite = [4]byte{0xFF, 0xFF, 0x00, 0xFF}

// spriteAddress returns the address of the low byte of a row of a
// sprite's pattern, flipped vertically if need be.
func (p *PPU) spriteAddress(tile, attributes byte, row int) uint16 {
	height := p.spriteHeight()
	if attributes&0x80 != 0 { // flip vertically
		row = height - 1 - row
	}

	if height == 16 {
		// 8x16 sprites pick their pattern table with bit 0 of the tile
		table := uint16(tile&0x01) * 0x1000
		tile &^= 0x01
		if row >= 8 {
			tile++
			row -= 8
		}
		return table + uint16(tile)*16 + uint16(row)
	}

	table := uint16(0x0000)
	if p.ctrl&ctrlSpriteTable != 0 {
		table = 0x1000
	}
	return table + uint16(tile)*16 + uint16(row)
}

// spritePixels returns a row of a sprite as 8 pixels, 4 bits each (2 for
// the palette, 2 for the color), flipped horizontally if need be.
func spritePixels(lo, hi, attributes byte) uint32 {
	palette := attributes & 0x03
	var data uint32
	for i := 0; i < 8; i++ {
		bit := 7 - i
		if attributes&0x40 != 0 { // flip horizontally
			bit = i
		}
		color := (lo>>bit)&0x01 | ((hi>>bit)&0x01)<<1
		data = data<<4 | uint32(palette<<2|color)
	}
	return data
}
