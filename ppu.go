package main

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
// Rendering is done a whole scanline at a time instead of dot by dot. This is
// accurate enough for most games, as long as they only change scrolling
// between scanlines (which is how split screen effects normally work).
//
// See: https://www.nesdev.org/wiki/PPU
type PPU struct {
	mapper Mapper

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
	openBus    byte // last value written to any register

	nametables [0x800]byte
	palette    [32]byte
	oam        [256]byte

	Scanline int
	Dot      int
	Frame    uint64 // incremented when a frame finishes rendering
	oddFrame bool

	nmiLine    bool // vblank && NMI enabled
	nmiPending bool

	// Each pixel is an index into the NES's 64 color palette
	FrameBuffer [ScreenWidth * ScreenHeight]byte
}

func NewPPU(mapper Mapper) *PPU {
	return &PPU{mapper: mapper}
}

// ReadRegister reads one of the registers at $2000-$2007, which are
// mirrored every 8 bytes up to $3FFF.
func (p *PPU) ReadRegister(address uint16) byte {
	switch address & 0x0007 {
	case 2: // PPUSTATUS
		// The low 5 bits are open bus. Reading clears vblank and the write toggle
		value := p.status&0xE0 | p.openBus&0x1F
		p.status &^= statusVBlank
		p.w = false
		p.updateNMI()
		return value
	case 4: // OAMDATA
		return p.oam[p.oamAddr]
	case 7: // PPUDATA
		address := p.v & 0x3FFF
		var value byte
		if address >= 0x3F00 {
			// Palette reads are not buffered, but the buffer is filled with
			// the nametable byte "underneath" the palette
			value = p.read(address)
			p.readBuffer = p.read(address - 0x1000)
		} else {
			value = p.readBuffer
			p.readBuffer = p.read(address)
		}
		p.incrementAddress()
		return value
	default:
		// The other registers are write only
		return p.openBus
	}
}

// WriteRegister writes one of the registers at $2000-$2007, which are
// mirrored every 8 bytes up to $3FFF.
func (p *PPU) WriteRegister(address uint16, value byte) {
	p.openBus = value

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
	p.oam[p.oamAddr] = value
	p.oamAddr++
}

// TakeNMI reports whether the PPU has signaled an NMI since it was last
// called.
func (p *PPU) TakeNMI() bool {
	pending := p.nmiPending
	p.nmiPending = false
	return pending
}

// The NMI is edge triggered: it fires when vblank and NMI enable are both
// set, but weren't before. Enabling NMIs during vblank fires one immediately.
func (p *PPU) updateNMI() {
	line := p.status&statusVBlank != 0 && p.ctrl&ctrlNMIEnable != 0
	if line && !p.nmiLine {
		p.nmiPending = true
	}
	p.nmiLine = line
}

func (p *PPU) incrementAddress() {
	if p.ctrl&ctrlIncrement32 != 0 {
		p.v += 32
	} else {
		p.v += 1
	}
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
		return p.mapper.PPURead(address)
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
		p.mapper.PPUWrite(address, value)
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

	switch p.mapper.Mirroring() {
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

// Step advances the PPU by one dot. The CPU clock is a third of the PPU's,
// so the PPU steps 3 times per CPU cycle.
func (p *PPU) Step() {
	rendering := p.renderingEnabled()

	switch {
	case p.Scanline < ScreenHeight:
		if p.Dot == 256 {
			p.renderScanline()
			if rendering {
				p.incrementY()
			}
		}
		if p.Dot == 257 && rendering {
			p.copyHorizontal()
		}
	case p.Scanline == 241 && p.Dot == 1:
		p.status |= statusVBlank
		p.Frame++
		p.updateNMI()
	case p.Scanline == 261:
		if p.Dot == 1 {
			p.status &^= statusVBlank | statusSprite0Hit | statusSpriteOverflow
			p.updateNMI()
		}
		if p.Dot == 257 && rendering {
			p.copyHorizontal()
		}
		if p.Dot == 280 && rendering {
			p.copyVertical()
		}
	}

	p.Dot++
	// With rendering enabled, the last dot of the pre-render line is skipped
	// on odd frames
	if p.Scanline == 261 && p.Dot == 340 && p.oddFrame && rendering {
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

// renderScanline draws the current scanline into the frame buffer.
func (p *PPU) renderScanline() {
	line := p.FrameBuffer[p.Scanline*ScreenWidth : (p.Scanline+1)*ScreenWidth]
	backdrop := p.read(0x3F00) & 0x3F

	if !p.renderingEnabled() {
		for x := range line {
			line[x] = backdrop
		}
		return
	}

	// Each pixel's 2 bit color within its palette, where 0 is transparent,
	// and which of the 4 background palettes it uses
	var bgColor, bgPalette [ScreenWidth]byte
	if p.mask&maskShowBackground != 0 {
		p.renderBackground(&bgColor, &bgPalette)
	}
	if p.mask&maskShowBackgroundL == 0 {
		for x := 0; x < 8; x++ {
			bgColor[x] = 0
		}
	}

	var spColor, spPalette [ScreenWidth]byte
	var spBehind, spIsZero [ScreenWidth]bool
	if p.mask&maskShowSprites != 0 {
		p.renderSprites(&spColor, &spPalette, &spBehind, &spIsZero)
	}
	if p.mask&maskShowSpritesL == 0 {
		for x := 0; x < 8; x++ {
			spColor[x] = 0
		}
	}

	for x := range line {
		bgOpaque := bgColor[x] != 0
		spOpaque := spColor[x] != 0

		// Sprite 0 hit: an opaque sprite 0 pixel overlaps an opaque
		// background pixel. It never happens at x=255.
		if spOpaque && bgOpaque && spIsZero[x] && x != 255 {
			p.status |= statusSprite0Hit
		}

		var address uint16
		switch {
		case spOpaque && (!spBehind[x] || !bgOpaque):
			address = 0x3F10 + uint16(spPalette[x])*4 + uint16(spColor[x])
		case bgOpaque:
			address = 0x3F00 + uint16(bgPalette[x])*4 + uint16(bgColor[x])
		default:
			address = 0x3F00
		}
		line[x] = p.read(address) & 0x3F
	}
}

// renderBackground reads the 33 tiles that overlap the scanline (the extra
// one is for fine X scrolling) starting at the position in v.
func (p *PPU) renderBackground(color, palette *[ScreenWidth]byte) {
	v := p.v
	fineY := (v >> 12) & 0x07
	table := uint16(0x0000)
	if p.ctrl&ctrlBackgroundTable != 0 {
		table = 0x1000
	}

	for tile := 0; tile < 33; tile++ {
		tileIndex := p.read(0x2000 | (v & 0x0FFF))

		// Each attribute byte holds the palettes for a 4x4 tile area, two
		// bits for each 2x2 tile quadrant
		attribute := p.read(0x23C0 | (v & 0x0C00) | ((v >> 4) & 0x38) | ((v >> 2) & 0x07))
		shift := ((v >> 4) & 0x04) | (v & 0x02)
		tilePalette := (attribute >> shift) & 0x03

		address := table + uint16(tileIndex)*16 + fineY
		lo := p.read(address)
		hi := p.read(address + 8)

		for bit := 0; bit < 8; bit++ {
			x := tile*8 + bit - int(p.x)
			if x < 0 || x >= ScreenWidth {
				continue
			}
			shift := 7 - bit
			color[x] = (lo>>shift)&0x01 | ((hi>>shift)&0x01)<<1
			palette[x] = tilePalette
		}

		v = incrementX(v)
	}
}

// renderSprites finds the first 8 sprites on the scanline and draws them,
// lower OAM indexes in front.
func (p *PPU) renderSprites(color, palette *[ScreenWidth]byte, behind, isZero *[ScreenWidth]bool) {
	height := 8
	if p.ctrl&ctrlSpriteSize8x16 != 0 {
		height = 16
	}

	count := 0
	for i := 0; i < 64; i++ {
		sprite := p.oam[i*4 : i*4+4]
		// sprites are drawn one line below their Y coordinate
		row := p.Scanline - (int(sprite[0]) + 1)
		if row < 0 || row >= height {
			continue
		}

		count++
		if count > 8 {
			p.status |= statusSpriteOverflow
			break
		}

		tile := sprite[1]
		attributes := sprite[2]
		if attributes&0x80 != 0 { // flip vertically
			row = height - 1 - row
		}

		var address uint16
		if height == 16 {
			// 8x16 sprites pick their pattern table with bit 0 of the tile
			table := uint16(tile&0x01) * 0x1000
			tile &^= 0x01
			if row >= 8 {
				tile++
				row -= 8
			}
			address = table + uint16(tile)*16 + uint16(row)
		} else {
			table := uint16(0x0000)
			if p.ctrl&ctrlSpriteTable != 0 {
				table = 0x1000
			}
			address = table + uint16(tile)*16 + uint16(row)
		}

		lo := p.read(address)
		hi := p.read(address + 8)

		for bit := 0; bit < 8; bit++ {
			x := int(sprite[3]) + bit
			if x >= ScreenWidth {
				break
			}
			// an earlier sprite already drew here
			if color[x] != 0 {
				continue
			}

			shift := 7 - bit
			if attributes&0x40 != 0 { // flip horizontally
				shift = bit
			}
			pixel := (lo>>shift)&0x01 | ((hi>>shift)&0x01)<<1
			if pixel == 0 {
				continue
			}

			color[x] = pixel
			palette[x] = attributes & 0x03
			behind[x] = attributes&0x20 != 0
			isZero[x] = i == 0
		}
	}
}
