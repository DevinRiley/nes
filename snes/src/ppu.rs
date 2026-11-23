//! The PPU draws the picture: up to 4 background layers of tiles, and up to
//! 128 sprites, in one of 8 modes, which choose how many layers there are
//! and how many colors each can use. Each pixel is chosen from a main
//! screen and a sub screen, which can be added or subtracted for
//! transparency effects, and windows can hide either in parts of the
//! screen.
//!
//! This draws a line at a time, so changes to the PPU's registers in the
//! middle of a line, which few games make, only take effect on the next
//! one. Changes between lines, through HDMA or interrupts, which many games
//! make, work.
//!
//! See: https://snes.nesdev.org/wiki/PPU_registers and
//! https://problemkaputt.de/fullsnes.htm

use crate::output::Output;

/// The frame is 512 pixels wide, enough for the high resolution modes.
/// Lines in the others have each pixel twice.
pub const WIDTH: usize = 512;
/// The most lines a frame shows, with overscan on
pub const HEIGHT: usize = 239;

// The layers, as numbered in the registers' bits
const BG1: usize = 0;
const BG2: usize = 1;
const BG3: usize = 2;
const BG4: usize = 3;
const OBJ: usize = 4;
const BACKDROP: usize = 5;

/// A pixel of one layer on a line: its color, and its place in front of or
/// behind the other layers' pixels.
#[derive(Clone, Copy, Default)]
struct Pixel {
    color: u16,
    /// Higher is in front, and 0 is transparent
    depth: u8,
    /// Which layer the pixel is from
    layer: u8,
    /// Whether color math can apply to it. Only sprites using palettes 4-7
    /// can have it.
    math: bool,
}

/// A row of 8 pixels of a sprite's tile, to draw: the sprite, its x, its
/// tile and attributes, the row of the sprite, and the column of tiles.
type Sliver = (usize, i16, u16, u8, u16, u16);

#[derive(Clone)]
pub struct Ppu {
    /// Video memory: 32K 16-bit words of tiles and tilemaps
    pub vram: Box<[u16; 0x8000]>,
    /// Color memory: 256 colors, in 15-bit BGR
    pub cgram: [u16; 256],
    /// Sprite memory: 128 sprites of 4 bytes, then 32 bytes with 2 more
    /// bits for each
    pub oam: [u8; 544],

    /// The picture, as RGB, a line at a time
    pub frame: Output<Vec<u32>>,
    /// Whether any line of the frame is high resolution
    pub frame_hires: bool,
    /// How many lines the frame shows: 224, or 239 with overscan
    pub frame_height: usize,

    // $2100: the screen can be turned off, and dimmed
    force_blank: bool,
    brightness: u8,

    // $2101-$2104: sprites
    obsel: u8,
    oam_address: u16,
    oam_reload: u16,
    oam_priority: bool,
    oam_latch: u8,

    // $2105-$210C: the backgrounds
    mode: u8,
    bg3_priority: bool,
    big_tiles: [bool; 4],
    mosaic_size: u8,
    mosaic: [bool; 4],
    tilemap: [u16; 4],
    tilemap_size: [u8; 4],
    tiles: [u16; 4],
    /// The scroll registers. Only the low 10 bits scroll, but writing the
    /// horizontal ones uses the others.
    hofs: [u16; 4],
    vofs: [u16; 4],
    scroll_latch: u8,

    // $2115-$2119: writing video memory
    vram_increment_high: bool,
    vram_step: u16,
    vram_remap: u8,
    vram_address: u16,
    vram_prefetch: u16,

    // $211A-$2120: Mode 7's transformation
    m7sel: u8,
    m7: [i16; 4],
    m7x: i16,
    m7y: i16,
    m7hofs: i16,
    m7vofs: i16,
    m7_latch: u8,
    m7b_last: u8,

    // $2121-$2122: writing color memory
    cg_address: u8,
    cg_latch: Option<u8>,
    cg_read_high: bool,

    // $2123-$212F: windows, and which layers each screen shows
    window_select: [u8; 6],
    window_logic: [u8; 6],
    window: [(u8, u8); 2],
    main_layers: u8,
    sub_layers: u8,
    main_windowed: u8,
    sub_windowed: u8,

    // $2130-$2133: color math, and display settings
    cgwsel: u8,
    cgadsub: u8,
    fixed_color: u16,
    setini: u8,

    // Reading the counters, and status
    latched_h: u16,
    latched_v: u16,
    counters_latched: bool,
    ophct_high: bool,
    opvct_high: bool,
    time_over: bool,
    range_over: bool,
    pub odd_frame: bool,
    /// The last value the CPU read from the PPU, which unused bits return
    open_bus: u8,

    /// Which line the console is on, to know when writes are allowed
    pub line: u16,

    /// Skip drawing, for frames nobody will see, like netplay's when it
    /// runs frames again after a rollback. The game can't tell.
    pub headless: bool,
}

impl Default for Ppu {
    fn default() -> Ppu {
        Ppu {
            vram: Box::new([0; 0x8000]),
            cgram: [0; 256],
            oam: [0; 544],
            frame: Output(vec![0; WIDTH * HEIGHT]),
            frame_hires: false,
            frame_height: 224,
            force_blank: true,
            brightness: 0,
            obsel: 0,
            oam_address: 0,
            oam_reload: 0,
            oam_priority: false,
            oam_latch: 0,
            mode: 0,
            bg3_priority: false,
            big_tiles: [false; 4],
            mosaic_size: 0,
            mosaic: [false; 4],
            tilemap: [0; 4],
            tilemap_size: [0; 4],
            tiles: [0; 4],
            hofs: [0; 4],
            vofs: [0; 4],
            scroll_latch: 0,
            vram_increment_high: false,
            vram_step: 1,
            vram_remap: 0,
            vram_address: 0,
            vram_prefetch: 0,
            m7sel: 0,
            m7: [0; 4],
            m7x: 0,
            m7y: 0,
            m7hofs: 0,
            m7vofs: 0,
            m7_latch: 0,
            m7b_last: 0,
            cg_address: 0,
            cg_latch: None,
            cg_read_high: false,
            window_select: [0; 6],
            window_logic: [0; 6],
            window: [(0, 0); 2],
            main_layers: 0,
            sub_layers: 0,
            main_windowed: 0,
            sub_windowed: 0,
            cgwsel: 0,
            cgadsub: 0,
            fixed_color: 0,
            setini: 0,
            latched_h: 0,
            latched_v: 0,
            counters_latched: false,
            ophct_high: false,
            opvct_high: false,
            time_over: false,
            range_over: false,
            odd_frame: false,
            open_bus: 0,
            line: 0,
            headless: false,
        }
    }
}

/// Sign extends a 13-bit value, as Mode 7's registers are.
fn sign_extend_13(value: u16) -> i16 {
    ((value << 3) as i16) >> 3
}

impl Ppu {
    /// A background's horizontal and vertical scroll, for debugging.
    pub fn scroll(&self, bg: usize) -> (u16, u16) {
        (self.hofs[bg] & 0x3FF, self.vofs[bg])
    }

    /// The lines that show the picture end here, and vertical blank starts.
    pub fn overscan(&self) -> bool {
        self.setini & 0x04 != 0
    }

    fn rendering(&self) -> bool {
        !self.force_blank && (self.line as usize) <= self.frame_height && self.line > 0
    }

    // Registers

    /// Writes a register at $2100-$213F, by its low byte.
    pub fn write(&mut self, register: u8, value: u8) {
        match register {
            0x00 => {
                // turning force blank off at the start of vertical blank
                // reloads the OAM address
                self.force_blank = value & 0x80 != 0;
                self.brightness = value & 0x0F;
            }
            0x01 => self.obsel = value,
            0x02 => {
                self.oam_reload = (self.oam_reload & 0x100) | value as u16;
                self.oam_address = self.oam_reload << 1;
            }
            0x03 => {
                self.oam_reload = (self.oam_reload & 0xFF) | ((value as u16 & 1) << 8);
                self.oam_priority = value & 0x80 != 0;
                self.oam_address = self.oam_reload << 1;
            }
            0x04 => self.write_oam(value),
            0x05 => {
                self.mode = value & 0x07;
                self.bg3_priority = value & 0x08 != 0;
                for bg in 0..4 {
                    self.big_tiles[bg] = value & (0x10 << bg) != 0;
                }
            }
            0x06 => {
                self.mosaic_size = value >> 4;
                for bg in 0..4 {
                    self.mosaic[bg] = value & (1 << bg) != 0;
                }
            }
            0x07..=0x0A => {
                let bg = (register - 0x07) as usize;
                self.tilemap[bg] = ((value as u16) & 0xFC) << 8;
                self.tilemap_size[bg] = value & 0x03;
            }
            0x0B => {
                self.tiles[BG1] = ((value as u16) & 0x0F) << 12;
                self.tiles[BG2] = ((value as u16) >> 4) << 12;
            }
            0x0C => {
                self.tiles[BG3] = ((value as u16) & 0x0F) << 12;
                self.tiles[BG4] = ((value as u16) >> 4) << 12;
            }
            0x0D..=0x14 => {
                // the scroll registers are written twice, low byte then
                // high, through a latch the 4 backgrounds share. Mode 7's
                // share the first 2 registers, through a latch of their own.
                let bg = ((register - 0x0D) / 2) as usize;
                let value16 = value as u16;
                if register & 1 == 1 {
                    // the first write's low 3 bits go into bits 8-10, and
                    // the second write moves them back, so the register
                    // keeps all 16 bits, and only 10 are used
                    self.hofs[bg] =
                        (value16 << 8) | (self.scroll_latch as u16 & !7) | (self.hofs[bg] >> 8 & 7);
                    self.scroll_latch = value;
                    if bg == 0 {
                        self.m7hofs = sign_extend_13((value16 << 8) | self.m7_latch as u16);
                        self.m7_latch = value;
                    }
                } else {
                    self.vofs[bg] = ((value16 << 8) | self.scroll_latch as u16) & 0x3FF;
                    self.scroll_latch = value;
                    if bg == 0 {
                        self.m7vofs = sign_extend_13((value16 << 8) | self.m7_latch as u16);
                        self.m7_latch = value;
                    }
                }
            }
            0x15 => {
                self.vram_increment_high = value & 0x80 != 0;
                self.vram_step = match value & 0x03 {
                    0 => 1,
                    1 => 32,
                    _ => 128,
                };
                self.vram_remap = (value >> 2) & 0x03;
            }
            0x16 => {
                self.vram_address = (self.vram_address & 0x7F00) | value as u16;
                self.vram_prefetch = self.vram[self.remapped_vram_address() as usize];
            }
            0x17 => {
                self.vram_address = (self.vram_address & 0x00FF) | ((value as u16 & 0x7F) << 8);
                self.vram_prefetch = self.vram[self.remapped_vram_address() as usize];
            }
            0x18 | 0x19 => {
                // video memory can only be written while it isn't being
                // drawn from
                let address = self.remapped_vram_address() as usize;
                if !self.rendering() {
                    let word = &mut self.vram[address];
                    *word = if register == 0x18 {
                        (*word & 0xFF00) | value as u16
                    } else {
                        (*word & 0x00FF) | (value as u16) << 8
                    };
                }
                if (register == 0x19) == self.vram_increment_high {
                    self.vram_address = (self.vram_address + self.vram_step) & 0x7FFF;
                }
            }
            0x1A => self.m7sel = value,
            0x1B..=0x1E => {
                let i = (register - 0x1B) as usize;
                self.m7[i] = ((value as u16) << 8 | self.m7_latch as u16) as i16;
                self.m7_latch = value;
                if register == 0x1C {
                    self.m7b_last = value;
                }
            }
            0x1F => {
                self.m7x = sign_extend_13((value as u16) << 8 | self.m7_latch as u16);
                self.m7_latch = value;
            }
            0x20 => {
                self.m7y = sign_extend_13((value as u16) << 8 | self.m7_latch as u16);
                self.m7_latch = value;
            }
            0x21 => {
                self.cg_address = value;
                self.cg_latch = None;
                self.cg_read_high = false;
            }
            0x22 => match self.cg_latch.take() {
                None => self.cg_latch = Some(value),
                Some(low) => {
                    self.cgram[self.cg_address as usize] = (value as u16 & 0x7F) << 8 | low as u16;
                    self.cg_address = self.cg_address.wrapping_add(1);
                }
            },
            0x23 => {
                self.window_select[BG1] = value & 0x0F;
                self.window_select[BG2] = value >> 4;
            }
            0x24 => {
                self.window_select[BG3] = value & 0x0F;
                self.window_select[BG4] = value >> 4;
            }
            0x25 => {
                self.window_select[OBJ] = value & 0x0F;
                self.window_select[BACKDROP] = value >> 4;
            }
            0x26 => self.window[0].0 = value,
            0x27 => self.window[0].1 = value,
            0x28 => self.window[1].0 = value,
            0x29 => self.window[1].1 = value,
            0x2A => {
                for bg in 0..4 {
                    self.window_logic[bg] = (value >> (bg * 2)) & 0x03;
                }
            }
            0x2B => {
                self.window_logic[OBJ] = value & 0x03;
                self.window_logic[BACKDROP] = (value >> 2) & 0x03;
            }
            0x2C => self.main_layers = value & 0x1F,
            0x2D => self.sub_layers = value & 0x1F,
            0x2E => self.main_windowed = value & 0x1F,
            0x2F => self.sub_windowed = value & 0x1F,
            0x30 => self.cgwsel = value,
            0x31 => self.cgadsub = value,
            0x32 => {
                // sets any of the fixed color's red, green, and blue
                let intensity = value as u16 & 0x1F;
                if value & 0x20 != 0 {
                    self.fixed_color = (self.fixed_color & !0x001F) | intensity;
                }
                if value & 0x40 != 0 {
                    self.fixed_color = (self.fixed_color & !0x03E0) | intensity << 5;
                }
                if value & 0x80 != 0 {
                    self.fixed_color = (self.fixed_color & !0x7C00) | intensity << 10;
                }
            }
            0x33 => {
                self.setini = value;
            }
            _ => {}
        }
    }

    /// Reads a register at $2100-$213F, by its low byte. h is the
    /// horizontal position, in dots, for latching the counters.
    pub fn read(&mut self, register: u8, h: u16) -> u8 {
        let value = match register {
            0x34..=0x36 => {
                let product = self.m7[0] as i32 * (self.m7b_last as i8) as i32;
                (product >> ((register - 0x34) * 8)) as u8
            }
            0x37 => {
                self.latch_counters(h);
                self.open_bus
            }
            0x38 => {
                let address = self.oam_address as usize;
                let value = if address < 0x200 {
                    self.oam[address]
                } else {
                    self.oam[0x200 | (address & 0x1F)]
                };
                self.oam_address = (self.oam_address + 1) & 0x3FF;
                value
            }
            0x39 | 0x3A => {
                let value = if register == 0x39 {
                    self.vram_prefetch as u8
                } else {
                    (self.vram_prefetch >> 8) as u8
                };
                if (register == 0x3A) == self.vram_increment_high {
                    self.vram_prefetch = self.vram[self.remapped_vram_address() as usize];
                    self.vram_address = (self.vram_address + self.vram_step) & 0x7FFF;
                }
                value
            }
            0x3B => {
                let color = self.cgram[self.cg_address as usize];
                let value = if self.cg_read_high {
                    self.cg_address = self.cg_address.wrapping_add(1);
                    (color >> 8) as u8 | (self.open_bus & 0x80)
                } else {
                    color as u8
                };
                self.cg_read_high = !self.cg_read_high;
                value
            }
            0x3C => {
                let value = if self.ophct_high {
                    (self.latched_h >> 8) as u8 & 1 | (self.open_bus & 0xFE)
                } else {
                    self.latched_h as u8
                };
                self.ophct_high = !self.ophct_high;
                value
            }
            0x3D => {
                let value = if self.opvct_high {
                    (self.latched_v >> 8) as u8 & 1 | (self.open_bus & 0xFE)
                } else {
                    self.latched_v as u8
                };
                self.opvct_high = !self.opvct_high;
                value
            }
            0x3E => {
                (self.time_over as u8) << 7
                    | (self.range_over as u8) << 6
                    | (self.open_bus & 0x10)
                    | 0x01
            }
            0x3F => {
                let value = (self.odd_frame as u8) << 7
                    | (self.counters_latched as u8) << 6
                    | (self.open_bus & 0x20)
                    | 0x03;
                self.counters_latched = false;
                self.ophct_high = false;
                self.opvct_high = false;
                value
            }
            _ => return self.open_bus,
        };
        self.open_bus = value;
        value
    }

    /// Records the counters' positions, for reading from $213C and $213D.
    pub fn latch_counters(&mut self, h: u16) {
        self.latched_h = h;
        self.latched_v = self.line;
        self.counters_latched = true;
    }

    fn write_oam(&mut self, value: u8) {
        let address = self.oam_address as usize;
        if address >= 0x200 {
            self.oam[0x200 | (address & 0x1F)] = value;
        } else if address & 1 == 0 {
            self.oam_latch = value;
        } else {
            self.oam[address - 1] = self.oam_latch;
            self.oam[address] = value;
        }
        self.oam_address = (self.oam_address + 1) & 0x3FF;
    }

    /// The video memory address, rearranged as VMAIN chooses, which makes
    /// writing tiles a row of pixels at a time easier.
    fn remapped_vram_address(&self) -> u16 {
        let a = self.vram_address;
        match self.vram_remap {
            0 => a,
            1 => (a & 0xFF00) | (a & 0x001F) << 3 | (a >> 5 & 7),
            2 => (a & 0xFE00) | (a & 0x003F) << 3 | (a >> 6 & 7),
            _ => (a & 0xFC00) | (a & 0x007F) << 3 | (a >> 7 & 7),
        }
    }

    /// At the start of vertical blank, the OAM address goes back to the
    /// one last written.
    pub fn start_vblank(&mut self) {
        if !self.force_blank {
            self.oam_address = self.oam_reload << 1;
        }
    }

    pub fn start_frame(&mut self) {
        self.frame_height = if self.overscan() { 239 } else { 224 };
        self.frame_hires = false;
        self.time_over = false;
        self.range_over = false;
        self.odd_frame = !self.odd_frame;
    }

    // Drawing

    /// Draws a line of the picture. Lines are numbered from 1, the first
    /// that's shown.
    pub fn render_line(&mut self, line: u16) {
        let row = line as usize - 1;
        if row >= HEIGHT {
            return;
        }
        if self.headless {
            // the sprite flags are the only part of drawing a game can see
            if !self.force_blank && (self.main_layers | self.sub_layers) & (1 << OBJ) != 0 {
                self.evaluate_sprites(line);
            }
            return;
        }
        let out = row * WIDTH;
        if self.force_blank {
            self.frame[out..out + WIDTH].fill(0);
            return;
        }

        let hires = matches!(self.mode, 5 | 6) || self.setini & 0x08 != 0;
        let mut bgs = [[Pixel::default(); 512]; 4];
        let layers = self.bg_layers();
        for &(bg, bpp) in &layers {
            if (self.main_layers | self.sub_layers) & (1 << bg) != 0 {
                if self.mode == 7 {
                    self.render_mode_7(bg, line, &mut bgs[bg]);
                } else {
                    self.render_bg(bg, bpp, line, &mut bgs[bg]);
                }
            }
        }
        let mut sprites = [Pixel::default(); 256];
        if (self.main_layers | self.sub_layers) & (1 << OBJ) != 0 {
            self.render_sprites(line, &mut sprites);
        }

        let hires_bgs = matches!(self.mode, 5 | 6);
        for x in 0..256 {
            // in high resolution, the sub screen's pixels are on the left
            // of each pair, and the main screen's on the right
            let (sub_x, main_x) = if hires_bgs {
                (2 * x, 2 * x + 1)
            } else {
                (x, x)
            };
            let main = self.screen_pixel(
                &bgs,
                &sprites,
                x,
                main_x,
                self.main_layers,
                self.main_windowed,
            );
            let sub =
                self.screen_pixel(&bgs, &sprites, x, sub_x, self.sub_layers, self.sub_windowed);
            let sub_color = if sub.layer as usize == BACKDROP {
                self.fixed_color
            } else {
                sub.color
            };
            let color = self.color_math(main, sub, x);
            let (left, right) = if hires {
                (sub_color, color)
            } else {
                (color, color)
            };
            self.frame[out + 2 * x] = self.rgb(left);
            self.frame[out + 2 * x + 1] = self.rgb(right);
        }
        if hires {
            self.frame_hires = true;
        }
    }

    /// The background layers each mode has, and their bits per pixel.
    fn bg_layers(&self) -> Vec<(usize, u32)> {
        match self.mode {
            0 => vec![(BG1, 2), (BG2, 2), (BG3, 2), (BG4, 2)],
            1 => vec![(BG1, 4), (BG2, 4), (BG3, 2)],
            2 => vec![(BG1, 4), (BG2, 4)],
            3 => vec![(BG1, 8), (BG2, 4)],
            4 => vec![(BG1, 8), (BG2, 2)],
            5 => vec![(BG1, 4), (BG2, 2)],
            6 => vec![(BG1, 4)],
            _ => {
                if self.setini & 0x40 != 0 {
                    vec![(BG1, 8), (BG2, 7)]
                } else {
                    vec![(BG1, 8)]
                }
            }
        }
    }

    /// How far in front a layer's pixel is, from its priority bit, or for
    /// sprites, its 2 priority bits. Each mode orders the layers
    /// differently.
    fn depth(&self, layer: usize, priority: u8) -> u8 {
        // front to back, as (layer, priority)
        const S: usize = OBJ;
        let order: &[(usize, u8)] = match self.mode {
            0 => &[
                (S, 3),
                (BG1, 1),
                (BG2, 1),
                (S, 2),
                (BG1, 0),
                (BG2, 0),
                (S, 1),
                (BG3, 1),
                (BG4, 1),
                (S, 0),
                (BG3, 0),
                (BG4, 0),
            ],
            1 if self.bg3_priority => &[
                (BG3, 1),
                (S, 3),
                (BG1, 1),
                (BG2, 1),
                (S, 2),
                (BG1, 0),
                (BG2, 0),
                (S, 1),
                (S, 0),
                (BG3, 0),
            ],
            1 => &[
                (S, 3),
                (BG1, 1),
                (BG2, 1),
                (S, 2),
                (BG1, 0),
                (BG2, 0),
                (S, 1),
                (BG3, 1),
                (S, 0),
                (BG3, 0),
            ],
            2..=5 => &[
                (S, 3),
                (BG1, 1),
                (S, 2),
                (BG2, 1),
                (S, 1),
                (BG1, 0),
                (S, 0),
                (BG2, 0),
            ],
            6 => &[(S, 3), (BG1, 1), (S, 2), (S, 1), (BG1, 0), (S, 0)],
            _ => &[
                (S, 3),
                (S, 2),
                (BG2, 1),
                (S, 1),
                (BG1, 0),
                (BG1, 1),
                (S, 0),
                (BG2, 0),
            ],
        };
        order
            .iter()
            .position(|&entry| entry == (layer, priority))
            .map_or(0, |i| (order.len() - i) as u8)
    }

    /// The pixel a screen shows: the front one of the layers it shows,
    /// leaving out layers hidden by windows, or the backdrop.
    fn screen_pixel(
        &self,
        bgs: &[[Pixel; 512]; 4],
        sprites: &[Pixel; 256],
        x: usize,
        bg_x: usize,
        layers: u8,
        windowed: u8,
    ) -> Pixel {
        let mut best = Pixel {
            color: self.cgram[0],
            depth: 0,
            layer: BACKDROP as u8,
            math: true,
        };
        for layer in 0..5 {
            if layers & (1 << layer) == 0 {
                continue;
            }
            let pixel = if layer == OBJ {
                sprites[x]
            } else {
                bgs[layer][bg_x]
            };
            if pixel.depth > best.depth
                && !(windowed & (1 << layer) != 0 && self.in_window(layer, x))
            {
                best = pixel;
            }
        }
        best
    }

    /// Whether a layer's windows cover a pixel.
    fn in_window(&self, layer: usize, x: usize) -> bool {
        let select = self.window_select[layer];
        let x = x as u8;
        let inside = |i: usize| {
            let (left, right) = self.window[i];
            let inside = x >= left && x <= right;
            inside != (select & (1 << (2 * i)) != 0)
        };
        match (select & 0x02 != 0, select & 0x08 != 0) {
            (false, false) => false,
            (true, false) => inside(0),
            (false, true) => inside(1),
            (true, true) => {
                let (a, b) = (inside(0), inside(1));
                match self.window_logic[layer] {
                    0 => a || b,
                    1 => a && b,
                    2 => a != b,
                    _ => a == b,
                }
            }
        }
    }

    /// Adds or subtracts the sub screen, or the fixed color, to or from the
    /// main screen's pixel.
    fn color_math(&self, main: Pixel, sub: Pixel, x: usize) -> u16 {
        let in_color_window = self.in_window(BACKDROP, x);
        let region = |setting: u8| match setting {
            0 => false,
            1 => !in_color_window,
            2 => in_color_window,
            _ => true,
        };
        let black = region(self.cgwsel >> 6);
        let no_math = region((self.cgwsel >> 4) & 3);
        let main_color = if black { 0 } else { main.color };

        let layer = main.layer as usize;
        if no_math || self.cgadsub & (1 << layer) == 0 || !main.math {
            return main_color;
        }
        let use_sub = self.cgwsel & 0x02 != 0 && sub.layer as usize != BACKDROP;
        let other = if use_sub { sub.color } else { self.fixed_color };
        let half = self.cgadsub & 0x40 != 0 && !black && (use_sub || self.cgwsel & 0x02 == 0);
        let subtract = self.cgadsub & 0x80 != 0;

        let mut result = 0;
        for shift in [0, 5, 10] {
            let a = (main_color >> shift & 0x1F) as i32;
            let b = (other >> shift & 0x1F) as i32;
            let mut c = if subtract { (a - b).max(0) } else { a + b };
            if half {
                c >>= 1;
            }
            result |= (c.min(31) as u16) << shift;
        }
        result
    }

    /// Converts a 15-bit BGR color to RGB, at the screen's brightness.
    fn rgb(&self, color: u16) -> u32 {
        let scale = |c: u16| {
            let c = (c & 0x1F) as u32 * (self.brightness as u32 + 1) / 16;
            c << 3 | c >> 2
        };
        scale(color) << 16 | scale(color >> 5) << 8 | scale(color >> 10)
    }

    /// The line a background shows on a line of the screen, with mosaic,
    /// which makes blocks of lines show the first one's pixels.
    fn mosaic_line(&self, bg: usize, line: u16) -> u16 {
        if self.mosaic[bg] && self.mosaic_size > 0 {
            let size = self.mosaic_size as u16 + 1;
            line - (line - 1) % size
        } else {
            line
        }
    }

    /// Reads a tilemap entry, for a tile position in the whole map, which
    /// is made of 1, 2, or 4 32x32 tile screens.
    fn tilemap_entry(&self, bg: usize, tile_x: u16, tile_y: u16) -> u16 {
        let size = self.tilemap_size[bg];
        let mut address = self.tilemap[bg] + (tile_y & 31) * 32 + (tile_x & 31);
        if tile_x & 32 != 0 && size & 1 != 0 {
            address += 0x400;
        }
        if tile_y & 32 != 0 && size & 2 != 0 {
            address += if size & 1 != 0 { 0x800 } else { 0x400 };
        }
        self.vram[(address & 0x7FFF) as usize]
    }

    /// Reads a pixel's color index from a tile's row of pixels, from video
    /// memory, where each pair of bit planes is stored as words, a row at a
    /// time.
    fn tile_pixel(&self, address: u16, bpp: u32, x: u16) -> u8 {
        let bit = 7 - (x & 7);
        let mut color = 0;
        for pair in 0..bpp / 2 {
            let word = self.vram[(address.wrapping_add(pair as u16 * 8) & 0x7FFF) as usize];
            color |= ((word >> bit & 1) as u8) << (2 * pair);
            color |= ((word >> (8 + bit) & 1) as u8) << (2 * pair + 1);
        }
        color
    }

    /// The color of a background pixel, from color memory, or for 8-bit
    /// pixels with direct color on, from the pixel and palette bits
    /// themselves.
    fn bg_color(&self, bg: usize, bpp: u32, index: u8, palette: u16) -> u16 {
        match bpp {
            2 => {
                let base = if self.mode == 0 { bg as u16 * 32 } else { 0 };
                self.cgram[(base + palette * 4 + index as u16) as usize & 0xFF]
            }
            4 => self.cgram[(palette * 16 + index as u16) as usize & 0xFF],
            _ => {
                if self.cgwsel & 0x01 != 0 {
                    let i = index as u16;
                    let red = (i & 0x07) << 2 | (palette & 1) << 1;
                    let green = (i >> 3 & 0x07) << 2 | (palette & 2);
                    let blue = (i >> 6 & 0x03) << 3 | (palette & 4);
                    red | green << 5 | blue << 10
                } else {
                    self.cgram[index as usize]
                }
            }
        }
    }

    /// Draws a tiled background's pixels on a line.
    fn render_bg(&self, bg: usize, bpp: u32, line: u16, out: &mut [Pixel; 512]) {
        let hires = matches!(self.mode, 5 | 6);
        let width = if hires { 512 } else { 256 };
        let tile_width = if self.big_tiles[bg] || hires { 16 } else { 8 };
        let tile_height = if self.big_tiles[bg] { 16 } else { 8 };
        let words_per_tile = (bpp * 4) as u16;
        let offset_per_tile = matches!(self.mode, 2 | 4 | 6);
        let mosaic = if self.mosaic[bg] {
            self.mosaic_size as usize + 1
        } else {
            1
        };
        let line = self.mosaic_line(bg, line);
        let hofs_scale = if hires { 2 } else { 1 };

        for screen_x in 0..width {
            let screen_x_mosaic = screen_x - screen_x % (mosaic * if hires { 2 } else { 1 });
            let mut hofs = self.hofs[bg] & 0x3FF;
            let mut vofs = self.vofs[bg];
            if offset_per_tile {
                self.apply_offset_per_tile(bg, screen_x_mosaic / hofs_scale, &mut hofs, &mut vofs);
            }
            let x = (screen_x_mosaic as u16).wrapping_add(hofs * hofs_scale as u16);
            let y = line.wrapping_add(vofs);

            let entry = self.tilemap_entry(bg, (x / tile_width) & 63, (y / tile_height) & 63);
            let mut tile_x = x % tile_width;
            let mut tile_y = y % tile_height;
            if entry & 0x4000 != 0 {
                tile_x = tile_width - 1 - tile_x;
            }
            if entry & 0x8000 != 0 {
                tile_y = tile_height - 1 - tile_y;
            }
            let mut tile = entry & 0x03FF;
            if tile_x >= 8 {
                tile += 1;
            }
            if tile_y >= 8 {
                tile += 16;
            }
            let address = self.tiles[bg]
                .wrapping_add((tile & 0x03FF) * words_per_tile)
                .wrapping_add(tile_y & 7);
            let index = self.tile_pixel(address, bpp, tile_x);
            if index == 0 {
                continue;
            }
            let palette = (entry >> 10) & 7;
            let priority = (entry >> 13 & 1) as u8;
            out[screen_x] = Pixel {
                color: self.bg_color(bg, bpp, index, palette),
                depth: self.depth(bg, priority),
                layer: bg as u8,
                math: true,
            };
        }
    }

    /// In modes 2, 4, and 6, each column of tiles of BG1 and BG2 can be
    /// scrolled differently, by values in BG3's tilemap.
    fn apply_offset_per_tile(&self, bg: usize, screen_x: usize, hofs: &mut u16, vofs: &mut u16) {
        let column = (screen_x as u16 + (*hofs & 7)) >> 3;
        if column == 0 {
            return;
        }
        let bg3_x = ((column - 1) * 8 + (self.hofs[BG3] & 0x3F8)) / 8;
        let bg3_y = self.vofs[BG3] / 8;
        let valid = 0x2000 << bg;
        let horizontal = self.tilemap_entry(BG3, bg3_x & 63, bg3_y & 63);
        if self.mode == 4 {
            if horizontal & valid != 0 {
                if horizontal & 0x8000 != 0 {
                    *vofs = horizontal & 0x3FF;
                } else {
                    *hofs = (horizontal & 0x3F8) | (*hofs & 7);
                }
            }
            return;
        }
        let vertical = self.tilemap_entry(BG3, bg3_x & 63, (bg3_y + 1) & 63);
        if horizontal & valid != 0 {
            *hofs = (horizontal & 0x3F8) | (*hofs & 7);
        }
        if vertical & valid != 0 {
            *vofs = vertical & 0x3FF;
        }
    }

    /// Draws Mode 7's background on a line: a single 1024x1024 pixel map,
    /// rotated, scaled, and skewed by a matrix.
    fn render_mode_7(&self, bg: usize, line: u16, out: &mut [Pixel; 512]) {
        let [a, b, c, d] = self.m7.map(|v| v as i32);
        let (cx, cy) = (self.m7x as i32, self.m7y as i32);
        // the scroll is clipped to 10 bits, plus a sign
        let clip = |v: i32| {
            if v & 0x2000 != 0 {
                v | !0x3FF
            } else {
                v & 0x3FF
            }
        };
        let hofs = clip(self.m7hofs as i32 - cx);
        let vofs = clip(self.m7vofs as i32 - cy);
        let y = if self.m7sel & 0x02 != 0 {
            255 - self.mosaic_line(bg, line) as i32
        } else {
            self.mosaic_line(bg, line) as i32
        };

        let base_x = ((a * hofs) & !63) + ((b * vofs) & !63) + ((b * y) & !63) + (cx << 8);
        let base_y = ((c * hofs) & !63) + ((d * vofs) & !63) + ((d * y) & !63) + (cy << 8);
        let mosaic = if self.mosaic[bg] {
            self.mosaic_size as usize + 1
        } else {
            1
        };
        let outside = self.m7sel >> 6;

        for screen_x in 0..256 {
            let screen_x_mosaic = (screen_x - screen_x % mosaic) as i32;
            let x = if self.m7sel & 0x01 != 0 {
                255 - screen_x_mosaic
            } else {
                screen_x_mosaic
            };
            let px = (base_x + a * x) >> 8;
            let py = (base_y + c * x) >> 8;
            let in_map = (0..1024).contains(&px) && (0..1024).contains(&py);
            let tile = match outside {
                _ if in_map => self.vram[((py >> 3 & 127) * 128 + (px >> 3 & 127)) as usize] & 0xFF,
                0 | 1 => self.vram[((py >> 3 & 127) * 128 + (px >> 3 & 127)) as usize] & 0xFF,
                2 => continue,
                _ => 0,
            };
            let pixel = (self.vram
                [((tile << 6) as i32 + (py & 7) * 8 + (px & 7)) as usize & 0x7FFF]
                >> 8) as u8;
            let (index, priority) = if bg == BG2 {
                (pixel & 0x7F, pixel >> 7)
            } else {
                (pixel, 0)
            };
            if index == 0 {
                continue;
            }
            let color = self.bg_color(bg, 8, index, 0);
            out[screen_x] = Pixel {
                color,
                depth: self.depth(bg, priority),
                layer: bg as u8,
                math: true,
            };
        }
    }

    /// The sizes of small and large sprites, chosen by OBSEL.
    fn sprite_sizes(&self) -> [(u16, u16); 2] {
        match self.obsel >> 5 {
            0 => [(8, 8), (16, 16)],
            1 => [(8, 8), (32, 32)],
            2 => [(8, 8), (64, 64)],
            3 => [(16, 16), (32, 32)],
            4 => [(16, 16), (64, 64)],
            5 => [(32, 32), (64, 64)],
            6 => [(16, 32), (32, 64)],
            _ => [(16, 32), (32, 32)],
        }
    }

    /// Finds the sprites on a line, and their tiles' rows of 8 pixels, as
    /// the PPU does before drawing them. The PPU can show 32 sprites on a
    /// line, and 34 rows of 8 pixels of their tiles, and sets flags, which
    /// games can read, when there are more. It returns the rows, the first
    /// sprites' last, and the first sprite, which is in front.
    fn evaluate_sprites(&mut self, line: u16) -> (Vec<Sliver>, usize) {
        let sizes = self.sprite_sizes();
        let first = if self.oam_priority {
            (self.oam_reload & 0xFE) as usize >> 1 & 0x7F
        } else {
            0
        };
        let row = line.wrapping_sub(1);

        // the sprites on the line, in order
        let mut on_line = Vec::with_capacity(32);
        for i in 0..128 {
            let sprite = (first + i) & 0x7F;
            let (x, y, _, _, size) = self.sprite(sprite, &sizes);
            let (width, height) = size;
            if row.wrapping_sub(y) & 0xFF >= height {
                continue;
            }
            if x > -(width as i16) && x < 256 {
                if on_line.len() == 32 {
                    self.range_over = true;
                    break;
                }
                on_line.push(sprite);
            }
        }

        // their tiles, fetched from the last sprite back, up to 34
        let mut slivers = Vec::with_capacity(34);
        'fetch: for &sprite in on_line.iter().rev() {
            let (x, y, tile, attributes, (width, height)) = self.sprite(sprite, &sizes);
            let mut sprite_row = row.wrapping_sub(y) & 0xFF;
            if attributes & 0x80 != 0 {
                sprite_row = height - 1 - sprite_row;
            }
            for column in 0..width / 8 {
                let sliver_x = x + (column * 8) as i16;
                if sliver_x <= -8 || sliver_x >= 256 {
                    continue;
                }
                if slivers.len() == 34 {
                    self.time_over = true;
                    break 'fetch;
                }
                let tile_column = if attributes & 0x40 != 0 {
                    width / 8 - 1 - column
                } else {
                    column
                };
                slivers.push((sprite, sliver_x, tile, attributes, sprite_row, tile_column));
            }
        }
        (slivers, first)
    }

    /// Draws the sprites on a line. Earlier sprites are in front of later
    /// ones.
    fn render_sprites(&mut self, line: u16, out: &mut [Pixel; 256]) {
        let (slivers, first) = self.evaluate_sprites(line);
        let base = (self.obsel as u16 & 0x07) << 13;
        let second_table = ((self.obsel as u16 >> 3 & 0x03) + 1) << 12;
        // draw the last fetched, the first sprites, last, so they're in
        // front
        let mut drawn = [u8::MAX; 256];
        for &(sprite, sliver_x, tile, attributes, sprite_row, tile_column) in slivers.iter() {
            let tile_row = sprite_row / 8;
            let name =
                ((tile & 0xF0) + (tile_row << 4)) & 0xF0 | ((tile & 0x0F) + tile_column) & 0x0F;
            let mut address = base.wrapping_add(name * 16).wrapping_add(sprite_row & 7);
            if attributes & 0x01 != 0 {
                address = address.wrapping_add(second_table);
            }
            let palette = (attributes >> 1 & 0x07) as u16;
            let priority = (attributes >> 4) & 0x03;
            for pixel in 0..8 {
                let x = sliver_x + pixel;
                if !(0..256).contains(&x) {
                    continue;
                }
                let x = x as usize;
                // an earlier sprite's pixel stays in front
                if drawn[x] != u8::MAX && (drawn[x] as usize) < self.sprite_order(sprite, first) {
                    continue;
                }
                let tile_x = if attributes & 0x40 != 0 {
                    7 - pixel
                } else {
                    pixel
                } as u16;
                let index = self.tile_pixel(address, 4, tile_x);
                if index == 0 {
                    continue;
                }
                drawn[x] = self.sprite_order(sprite, first) as u8;
                out[x] = Pixel {
                    color: self.cgram[(128 + palette * 16 + index as u16) as usize],
                    depth: self.depth(OBJ, priority),
                    layer: OBJ as u8,
                    math: palette >= 4,
                };
            }
        }
    }

    /// A sprite's position in the order sprites are in front of each other.
    fn sprite_order(&self, sprite: usize, first: usize) -> usize {
        (sprite + 128 - first) & 0x7F
    }

    /// A sprite's x and y, tile, attributes, and size, from OAM.
    fn sprite(&self, sprite: usize, sizes: &[(u16, u16); 2]) -> (i16, u16, u16, u8, (u16, u16)) {
        let entry = &self.oam[sprite * 4..sprite * 4 + 4];
        let high = self.oam[0x200 + sprite / 4] >> ((sprite % 4) * 2);
        let x = entry[0] as i16 | if high & 1 != 0 { -256 } else { 0 };
        (
            x,
            entry[1] as u16,
            entry[2] as u16,
            entry[3],
            sizes[(high >> 1 & 1) as usize],
        )
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn horizontal_scroll_takes_two_writes() {
        // every value, written low byte then high byte, as games do
        let mut ppu = Ppu::default();
        for value in 0..0x400u16 {
            ppu.write(0x0D, value as u8);
            ppu.write(0x0D, (value >> 8) as u8);
            assert_eq!(ppu.scroll(BG1).0, value, "writing {value:#X}");
        }
    }
}
