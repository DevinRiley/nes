//! The console: the CPU, and everything it reaches through its bus. The
//! bus decides how long each of the CPU's cycles takes, and runs the rest
//! of the console in step with it: the PPU a line at a time, DMA, HDMA, and
//! interrupts.
//!
//! Time is counted in master clock cycles, at about 21.477MHz. A line is
//! 1364 of them, 340 dots of the PPU's 4, and a frame is 262 lines.
//!
//! See: https://snes.nesdev.org/wiki/Timing and
//! https://snes.nesdev.org/wiki/Memory_map

use crate::apu::{self, Apu};
use crate::cartridge::Cartridge;
use crate::cpu::{self, Cpu};
use crate::ppu::Ppu;

/// The buttons on a controller, in the order the console reads them.
pub mod buttons {
    pub const B: u16 = 0x8000;
    pub const Y: u16 = 0x4000;
    pub const SELECT: u16 = 0x2000;
    pub const START: u16 = 0x1000;
    pub const UP: u16 = 0x0800;
    pub const DOWN: u16 = 0x0400;
    pub const LEFT: u16 = 0x0200;
    pub const RIGHT: u16 = 0x0100;
    pub const A: u16 = 0x0080;
    pub const X: u16 = 0x0040;
    pub const L: u16 = 0x0020;
    pub const R: u16 = 0x0010;
}

const CLOCKS_PER_LINE: u16 = 1364;
const LINES_PER_FRAME: u16 = 262;
/// When each line is drawn: the start of horizontal blank, dot 274
const RENDER_CLOCK: u16 = 1096;
/// When HDMA transfers for the next line, dot 276
const HDMA_CLOCK: u16 = 1104;
/// When the CPU pauses for 40 clocks, while the work RAM is refreshed
const REFRESH_CLOCK: u16 = 536;

/// How DMA channels move bytes to and from the PPU's registers: the offsets
/// from the channel's register of each byte in turn, for each mode.
const TRANSFER_PATTERNS: [&[u8]; 8] = [
    &[0],
    &[0, 1],
    &[0, 0],
    &[0, 0, 1, 1],
    &[0, 1, 2, 3],
    &[0, 1, 0, 1],
    &[0, 0],
    &[0, 0, 1, 1],
];

/// A DMA channel, which copies bytes between the CPU's address space and
/// the PPU's registers, either all at once (DMA), or a few on each line
/// (HDMA), from a table of what to write for which lines.
#[derive(Clone, Copy, Default)]
struct Channel {
    /// Direction, HDMA's indirect mode, how the address steps, and the
    /// transfer pattern
    params: u8,
    /// The PPU register, $21xx
    b_address: u8,
    /// The address in the CPU's address space, or HDMA's table
    a_address: u16,
    a_bank: u8,
    /// DMA's byte count, or indirect HDMA's data address
    count: u16,
    indirect_bank: u8,
    /// Where HDMA is in its table
    table_address: u16,
    /// HDMA's count of lines until the table's next entry, and whether
    /// to write on each of them
    line_counter: u8,
    unused: u8,

    hdma_transfer: bool,
    hdma_done: bool,
}

impl Channel {
    fn indirect(&self) -> bool {
        self.params & 0x40 != 0
    }

    fn pattern(&self) -> &'static [u8] {
        TRANSFER_PATTERNS[(self.params & 0x07) as usize]
    }
}

/// Everything the CPU reaches through its bus.
#[derive(Clone)]
pub struct Hardware {
    pub ppu: Ppu,
    pub cartridge: Cartridge,
    pub(crate) wram: Box<[u8; 0x20000]>,
    wram_address: u32,

    /// Master clock cycles since power on
    pub clock: u64,
    /// The position in the frame: master clocks into the line, and the line
    h: u16,
    v: u16,
    /// Set when a frame's picture is finished, at the start of vertical blank
    pub frame_ready: bool,
    pub frames: u64,

    // $4200-$420D: interrupts, timers, multiplication and division, DMA,
    // and ROM speed
    nmitimen: u8,
    nmi_flag: bool,
    nmi_pending: bool,
    irq_flag: bool,
    htime: u16,
    vtime: u16,
    wrio: u8,
    multiplicand: u8,
    dividend: u16,
    quotient: u16,
    product: u16,
    fast_rom: bool,
    channels: [Channel; 8],
    hdma_enabled: u8,

    // Controllers
    pub buttons: [u16; 2],
    joypad_latch: bool,
    joypad_shift: [u16; 2],
    auto_joypad: [u16; 2],

    /// The sound system, which runs behind the CPU, and catches up when
    /// the CPU uses the ports to it, and at the end of each frame
    pub apu: Apu,

    /// The last value on the data bus, which unmapped addresses read as
    open_bus: u8,
}

impl Hardware {
    fn new(cartridge: Cartridge) -> Hardware {
        Hardware {
            ppu: Ppu::default(),
            cartridge,
            wram: Box::new([0x55; 0x20000]),
            wram_address: 0,
            clock: 0,
            h: 0,
            v: 0,
            frame_ready: false,
            frames: 0,
            nmitimen: 0,
            nmi_flag: false,
            nmi_pending: false,
            irq_flag: false,
            htime: 0x1FF,
            vtime: 0x1FF,
            wrio: 0xFF,
            multiplicand: 0xFF,
            dividend: 0xFFFF,
            quotient: 0,
            product: 0,
            fast_rom: false,
            channels: [Channel {
                params: 0xFF,
                b_address: 0xFF,
                hdma_done: true,
                ..Channel::default()
            }; 8],
            hdma_enabled: 0,
            buttons: [0; 2],
            joypad_latch: false,
            joypad_shift: [0; 2],
            auto_joypad: [0; 2],
            apu: Apu::default(),
            open_bus: 0,
        }
    }

    /// The last line of the picture. Vertical blank starts after it.
    fn last_visible_line(&self) -> u16 {
        if self.ppu.overscan() { 239 } else { 224 }
    }

    /// How many master clocks the CPU takes to access an address: 6 for
    /// fast memory, 8 for slow, and 12 for the controller ports.
    fn speed(&self, address: u32) -> u16 {
        let bank = address >> 16;
        let offset = address & 0xFFFF;
        if bank & 0x40 == 0 {
            match offset {
                0x0000..=0x1FFF => 8,
                0x2000..=0x3FFF => 6,
                0x4000..=0x41FF => 12,
                0x4200..=0x5FFF => 6,
                0x6000..=0x7FFF => 8,
                _ if bank & 0x80 != 0 && self.fast_rom => 6,
                _ => 8,
            }
        } else if bank & 0x80 != 0 && self.fast_rom {
            6
        } else {
            8
        }
    }

    // Time

    /// Runs the console for some master clock cycles: the PPU's lines,
    /// HDMA, and interrupts, which happen at points in each line.
    fn tick(&mut self, clocks: u16) {
        let mut remaining = clocks as u32;
        while remaining > 0 {
            let next = self.next_event();
            let step = remaining.min((next - self.h) as u32) as u16;
            self.h += step;
            self.clock += step as u64;
            remaining -= step as u32;
            if self.h == next {
                remaining += self.event() as u32;
            }
        }
    }

    /// The H position of the next thing that happens on this line.
    fn next_event(&self) -> u16 {
        let mut next = CLOCKS_PER_LINE;
        for point in [REFRESH_CLOCK, RENDER_CLOCK, HDMA_CLOCK, self.irq_clock()] {
            if point > self.h && point < next {
                next = point;
            }
        }
        next
    }

    /// The H position the timer IRQ fires at, on lines it fires on.
    fn irq_clock(&self) -> u16 {
        if self.nmitimen & 0x10 != 0 {
            self.htime.saturating_mul(4) + 14
        } else {
            10
        }
    }

    /// Does whatever happens at the current position, returning how many
    /// clocks the CPU is paused for.
    fn event(&mut self) -> u16 {
        let mut paused = 0;
        if self.h == REFRESH_CLOCK {
            paused += 40;
        }
        let visible = self.v >= 1 && self.v <= self.last_visible_line();
        if self.h == RENDER_CLOCK && visible {
            self.ppu.render_line(self.v);
        }
        if self.h == HDMA_CLOCK && self.v <= self.last_visible_line() {
            paused += self.run_hdma();
        }
        if self.h == self.irq_clock() {
            self.check_irq();
        }
        if self.h == CLOCKS_PER_LINE {
            self.h = 0;
            self.start_line();
        }
        paused
    }

    fn check_irq(&mut self) {
        let fires = match self.nmitimen & 0x30 {
            0x10 => self.htime < 340,
            0x20 => self.v == self.vtime,
            0x30 => self.v == self.vtime && self.htime < 340,
            _ => false,
        };
        if fires {
            self.irq_flag = true;
        }
    }

    fn start_line(&mut self) {
        self.v += 1;
        if self.v == LINES_PER_FRAME {
            self.v = 0;
            self.frames += 1;
            self.nmi_flag = false;
            self.ppu.start_frame();
            self.init_hdma();
        }
        self.ppu.line = self.v;
        if self.v == self.last_visible_line() + 1 {
            self.start_vblank();
        }
    }

    fn start_vblank(&mut self) {
        self.frame_ready = true;
        self.ppu.start_vblank();
        self.nmi_flag = true;
        if self.nmitimen & 0x80 != 0 {
            self.nmi_pending = true;
        }
        if self.nmitimen & 0x01 != 0 {
            self.auto_joypad = self.buttons;
        }
    }

    // DMA

    /// Reads from the CPU's address space for DMA, which can't reach the
    /// PPU's registers or DMA's own.
    fn dma_read(&mut self, address: u32) -> u8 {
        let offset = address & 0xFFFF;
        if address & 0x40_0000 == 0
            && ((0x2100..=0x21FF).contains(&offset) || (0x4300..=0x437F).contains(&offset))
        {
            return self.open_bus;
        }
        self.read_address(address)
    }

    fn dma_write(&mut self, address: u32, value: u8) {
        let offset = address & 0xFFFF;
        if address & 0x40_0000 == 0
            && ((0x2100..=0x21FF).contains(&offset) || (0x4300..=0x437F).contains(&offset))
        {
            return;
        }
        self.write_address(address, value);
    }

    /// Copies a byte between the CPU's address space and a PPU register.
    fn transfer(&mut self, channel: usize, a: u32, b: u8) {
        if self.channels[channel].params & 0x80 == 0 {
            let value = self.dma_read(a);
            self.write_b(b, value);
        } else {
            let value = self.read_b(b);
            self.dma_write(a, value);
        }
    }

    /// Runs DMA on the channels written to $420B, which pauses the CPU
    /// until it's done.
    fn run_dma(&mut self, channels: u8) {
        self.tick(8);
        for channel in 0..8 {
            if channels & (1 << channel) == 0 {
                continue;
            }
            self.tick(8);
            let pattern = self.channels[channel].pattern();
            let mut i = 0;
            loop {
                let c = self.channels[channel];
                let b = c.b_address.wrapping_add(pattern[i % pattern.len()]);
                self.transfer(channel, (c.a_bank as u32) << 16 | c.a_address as u32, b);
                self.tick(8);
                let c = &mut self.channels[channel];
                match c.params >> 3 & 0x03 {
                    0 => c.a_address = c.a_address.wrapping_add(1),
                    2 => c.a_address = c.a_address.wrapping_sub(1),
                    _ => {}
                }
                c.count = c.count.wrapping_sub(1);
                i += 1;
                if c.count == 0 {
                    break;
                }
            }
        }
    }

    /// Reads a byte of an HDMA table.
    fn read_table(&mut self, channel: usize) -> u8 {
        let c = &mut self.channels[channel];
        let address = (c.a_bank as u32) << 16 | c.table_address as u32;
        c.table_address = c.table_address.wrapping_add(1);
        self.dma_read(address)
    }

    /// Reads an HDMA table's next entry: a line count, and for indirect
    /// HDMA, the address of the data to write.
    fn next_hdma_entry(&mut self, channel: usize) {
        let count = self.read_table(channel);
        self.channels[channel].line_counter = count;
        if self.channels[channel].indirect() {
            let low = self.read_table(channel) as u16;
            let high = self.read_table(channel) as u16;
            self.channels[channel].count = low | high << 8;
        }
        self.channels[channel].hdma_done = count == 0;
        self.channels[channel].hdma_transfer = true;
    }

    /// Starts HDMA over, at the start of a frame, with the tables of the
    /// channels that are on. The others can be turned on during the frame,
    /// and carry on from their table address and line counter, which the
    /// game sets itself.
    fn init_hdma(&mut self) {
        let any_on = self.hdma_enabled != 0;
        for channel in 0..8 {
            let c = &mut self.channels[channel];
            c.hdma_done = false;
            c.hdma_transfer = any_on;
            if self.hdma_enabled & (1 << channel) != 0 {
                c.table_address = c.a_address;
                self.next_hdma_entry(channel);
            }
        }
    }

    /// Runs HDMA for a line, returning how long it paused the CPU.
    fn run_hdma(&mut self) -> u16 {
        let active: Vec<usize> = (0..8)
            .filter(|&c| self.hdma_enabled & (1 << c) != 0 && !self.channels[c].hdma_done)
            .collect();
        if active.is_empty() {
            return 0;
        }
        let mut clocks = 18;
        for &channel in &active {
            clocks += 8;
            if !self.channels[channel].hdma_transfer {
                continue;
            }
            let c = self.channels[channel];
            for &offset in c.pattern() {
                let c = &mut self.channels[channel];
                let address = if c.indirect() {
                    let address = (c.indirect_bank as u32) << 16 | c.count as u32;
                    c.count = c.count.wrapping_add(1);
                    address
                } else {
                    let address = (c.a_bank as u32) << 16 | c.table_address as u32;
                    c.table_address = c.table_address.wrapping_add(1);
                    address
                };
                let b = c.b_address.wrapping_add(offset);
                self.transfer(channel, address, b);
                clocks += 8;
            }
        }
        for &channel in &active {
            let c = &mut self.channels[channel];
            c.line_counter = c.line_counter.wrapping_sub(1);
            c.hdma_transfer = c.line_counter & 0x80 != 0;
            if c.line_counter & 0x7F == 0 {
                self.next_hdma_entry(channel);
                clocks += 8;
            }
        }
        clocks
    }

    /// Reads the console's work RAM, for debugging and tools.
    pub fn wram(&self, address: usize) -> u8 {
        self.wram[address & 0x1FFFF]
    }

    /// Runs the sound system up to the CPU's time.
    pub fn sync_apu(&mut self) {
        let cycles = (self.clock as u128 * apu::SPC_HZ as u128 / apu::MASTER_HZ as u128) as u64;
        self.apu.run_to(cycles);
    }

    // Reading and writing

    /// Reads one of the PPU's registers, or the sound CPU's ports, or work
    /// RAM, on the B bus, at $21xx.
    fn read_b(&mut self, register: u8) -> u8 {
        match register {
            0x00..=0x3F => self.ppu.read(register, self.h / 4),
            0x40..=0x7F => {
                self.sync_apu();
                self.apu.bus.to_cpu[(register & 3) as usize]
            }
            0x80 => {
                let value = self.wram[self.wram_address as usize];
                self.wram_address = (self.wram_address + 1) & 0x1FFFF;
                value
            }
            _ => self.open_bus,
        }
    }

    fn write_b(&mut self, register: u8, value: u8) {
        match register {
            0x00..=0x3F => self.ppu.write(register, value),
            0x40..=0x7F => {
                self.sync_apu();
                self.apu.bus.from_cpu[(register & 3) as usize] = value;
            }
            0x80 => {
                self.wram[self.wram_address as usize] = value;
                self.wram_address = (self.wram_address + 1) & 0x1FFFF;
            }
            0x81 => self.wram_address = (self.wram_address & 0x1FF00) | value as u32,
            0x82 => self.wram_address = (self.wram_address & 0x100FF) | (value as u32) << 8,
            0x83 => self.wram_address = (self.wram_address & 0x0FFFF) | (value as u32 & 1) << 16,
            _ => {}
        }
    }

    fn read_address(&mut self, address: u32) -> u8 {
        let bank = address >> 16;
        let offset = address & 0xFFFF;
        if bank == 0x7E || bank == 0x7F {
            return self.wram[(address - 0x7E_0000) as usize];
        }
        if bank & 0x40 == 0 {
            match offset {
                0x0000..=0x1FFF => return self.wram[offset as usize],
                0x2100..=0x21FF => return self.read_b(offset as u8),
                0x4016 => return self.read_joypad(0) | (self.open_bus & 0xFC),
                0x4017 => return self.read_joypad(1) | 0x1C | (self.open_bus & 0xE0),
                0x4200..=0x421F => return self.read_cpu_register(offset as u16),
                0x4300..=0x437F => return self.read_dma_register(offset as u16),
                _ => {}
            }
        }
        self.cartridge.read(address).unwrap_or(self.open_bus)
    }

    fn write_address(&mut self, address: u32, value: u8) {
        let bank = address >> 16;
        let offset = address & 0xFFFF;
        if bank == 0x7E || bank == 0x7F {
            self.wram[(address - 0x7E_0000) as usize] = value;
            return;
        }
        if bank & 0x40 == 0 {
            match offset {
                0x0000..=0x1FFF => return self.wram[offset as usize] = value,
                0x2100..=0x21FF => return self.write_b(offset as u8, value),
                0x4016 => {
                    let latch = value & 1 != 0;
                    if latch {
                        self.joypad_shift = self.buttons;
                    }
                    self.joypad_latch = latch;
                    return;
                }
                0x4200..=0x421F => return self.write_cpu_register(offset as u16, value),
                0x4300..=0x437F => return self.write_dma_register(offset as u16, value),
                _ => {}
            }
        }
        self.cartridge.write(address, value);
    }

    /// Reads the next button of a controller, one at a time.
    fn read_joypad(&mut self, controller: usize) -> u8 {
        if self.joypad_latch {
            self.joypad_shift[controller] = self.buttons[controller];
        }
        let bit = (self.joypad_shift[controller] >> 15) as u8;
        // after the 16 bits, the controller reads 1s
        self.joypad_shift[controller] = self.joypad_shift[controller] << 1 | 1;
        bit
    }

    fn read_cpu_register(&mut self, address: u16) -> u8 {
        match address {
            0x4210 => {
                // reading acknowledges the NMI
                let value = (self.nmi_flag as u8) << 7 | (self.open_bus & 0x70) | 0x02;
                self.nmi_flag = false;
                value
            }
            0x4211 => {
                let value = (self.irq_flag as u8) << 7 | (self.open_bus & 0x7F);
                self.irq_flag = false;
                value
            }
            0x4212 => {
                let vblank = self.v > self.last_visible_line();
                let hblank = self.h < 4 || self.h >= RENDER_CLOCK;
                let auto_joypad = self.nmitimen & 0x01 != 0
                    && self.v > self.last_visible_line()
                    && self.v <= self.last_visible_line() + 3;
                (vblank as u8) << 7
                    | (hblank as u8) << 6
                    | (self.open_bus & 0x3E)
                    | auto_joypad as u8
            }
            0x4213 => self.wrio,
            0x4214 => self.quotient as u8,
            0x4215 => (self.quotient >> 8) as u8,
            0x4216 => self.product as u8,
            0x4217 => (self.product >> 8) as u8,
            0x4218 => self.auto_joypad[0] as u8,
            0x4219 => (self.auto_joypad[0] >> 8) as u8,
            0x421A => self.auto_joypad[1] as u8,
            0x421B => (self.auto_joypad[1] >> 8) as u8,
            0x421C..=0x421F => 0,
            _ => self.open_bus,
        }
    }

    fn write_cpu_register(&mut self, address: u16, value: u8) {
        match address {
            0x4200 => {
                // enabling the NMI during vertical blank fires it
                if value & 0x80 != 0 && self.nmitimen & 0x80 == 0 && self.nmi_flag {
                    self.nmi_pending = true;
                }
                if value & 0x30 == 0 {
                    self.irq_flag = false;
                }
                self.nmitimen = value;
            }
            0x4201 => {
                // clearing bit 7 latches the PPU's counters
                if self.wrio & 0x80 != 0 && value & 0x80 == 0 {
                    self.ppu.latch_counters(self.h / 4);
                }
                self.wrio = value;
            }
            0x4202 => self.multiplicand = value,
            0x4203 => {
                self.product = self.multiplicand as u16 * value as u16;
                self.quotient = value as u16;
            }
            0x4204 => self.dividend = (self.dividend & 0xFF00) | value as u16,
            0x4205 => self.dividend = (self.dividend & 0x00FF) | (value as u16) << 8,
            0x4206 => {
                if value == 0 {
                    self.quotient = 0xFFFF;
                    self.product = self.dividend;
                } else {
                    self.quotient = self.dividend / value as u16;
                    self.product = self.dividend % value as u16;
                }
            }
            0x4207 => self.htime = (self.htime & 0x100) | value as u16,
            0x4208 => self.htime = (self.htime & 0x0FF) | (value as u16 & 1) << 8,
            0x4209 => self.vtime = (self.vtime & 0x100) | value as u16,
            0x420A => self.vtime = (self.vtime & 0x0FF) | (value as u16 & 1) << 8,
            0x420B => self.run_dma(value),
            0x420C => self.hdma_enabled = value,
            0x420D => self.fast_rom = value & 0x01 != 0,
            _ => {}
        }
    }

    fn read_dma_register(&mut self, address: u16) -> u8 {
        let c = &self.channels[(address >> 4 & 0x07) as usize];
        match address & 0x0F {
            0x0 => c.params,
            0x1 => c.b_address,
            0x2 => c.a_address as u8,
            0x3 => (c.a_address >> 8) as u8,
            0x4 => c.a_bank,
            0x5 => c.count as u8,
            0x6 => (c.count >> 8) as u8,
            0x7 => c.indirect_bank,
            0x8 => c.table_address as u8,
            0x9 => (c.table_address >> 8) as u8,
            0xA => c.line_counter,
            0xB | 0xF => c.unused,
            _ => self.open_bus,
        }
    }

    fn write_dma_register(&mut self, address: u16, value: u8) {
        let c = &mut self.channels[(address >> 4 & 0x07) as usize];
        match address & 0x0F {
            0x0 => c.params = value,
            0x1 => c.b_address = value,
            0x2 => c.a_address = (c.a_address & 0xFF00) | value as u16,
            0x3 => c.a_address = (c.a_address & 0x00FF) | (value as u16) << 8,
            0x4 => c.a_bank = value,
            0x5 => c.count = (c.count & 0xFF00) | value as u16,
            0x6 => c.count = (c.count & 0x00FF) | (value as u16) << 8,
            0x7 => c.indirect_bank = value,
            0x8 => c.table_address = (c.table_address & 0xFF00) | value as u16,
            0x9 => c.table_address = (c.table_address & 0x00FF) | (value as u16) << 8,
            0xA => c.line_counter = value,
            0xB | 0xF => c.unused = value,
            _ => {}
        }
    }
}

impl cpu::Bus for Hardware {
    fn read(&mut self, address: u32) -> u8 {
        self.tick(self.speed(address));
        let value = self.read_address(address);
        self.open_bus = value;
        value
    }

    fn write(&mut self, address: u32, value: u8) {
        self.tick(self.speed(address));
        self.open_bus = value;
        self.write_address(address, value);
    }

    fn idle(&mut self) {
        self.tick(6);
    }
}

#[derive(Clone)]
pub struct Snes {
    pub cpu: Cpu,
    pub hardware: Hardware,
}

impl Snes {
    pub fn new(rom: &[u8]) -> Result<Snes, String> {
        let cartridge = Cartridge::new(rom)?;
        let mut snes = Snes {
            cpu: Cpu::new(),
            hardware: Hardware::new(cartridge),
        };
        snes.cpu.reset(&mut snes.hardware);
        Ok(snes)
    }

    /// Runs the CPU's next instruction, or interrupt.
    pub fn step(&mut self) {
        if self.hardware.nmi_pending {
            self.hardware.nmi_pending = false;
            self.cpu.nmi = true;
        }
        self.cpu.irq = self.hardware.irq_flag;
        self.cpu.step(&mut self.hardware);
    }

    /// Runs until the PPU finishes a frame.
    pub fn run_frame(&mut self) {
        self.hardware.frame_ready = false;
        while !self.hardware.frame_ready {
            self.step();
        }
        self.hardware.sync_apu();
    }

    /// The game's save: the cartridge's battery backed RAM, where games
    /// like Super Mario World save the player's progress. It's empty for
    /// games without one.
    pub fn save_ram(&self) -> &[u8] {
        &self.hardware.cartridge.sram
    }

    /// Loads the game's save, from save_ram, before the game reads it, so
    /// before running any frames.
    pub fn load_save_ram(&mut self, data: &[u8]) -> Result<(), String> {
        let sram = &mut self.hardware.cartridge.sram;
        if data.len() != sram.len() {
            return Err(format!(
                "this game's save is {} bytes, not {}",
                sram.len(),
                data.len()
            ));
        }
        sram.copy_from_slice(data);
        Ok(())
    }

    /// Moves the sound made since the last call into out, as 16-bit
    /// samples, left then right, at 32kHz.
    pub fn take_audio(&mut self, out: &mut Vec<i16>) {
        out.append(&mut self.hardware.apu.bus.dsp.output);
    }

    /// Sets which buttons are down on controller 1 or 2, from buttons.
    pub fn set_buttons(&mut self, controller: usize, buttons: u16) {
        self.hardware.buttons[controller - 1] = buttons;
    }

    /// The picture, 512 pixels wide, as RGB, and how many lines it has.
    /// When no line was high resolution, each pixel is there twice.
    pub fn frame(&self) -> (&[u32], usize, bool) {
        let ppu = &self.hardware.ppu;
        (&ppu.frame, ppu.frame_height, ppu.frame_hires)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    /// A LoROM with 8KB of save RAM, whose code writes $42 to the start of
    /// it, then loops.
    fn rom_with_save() -> Vec<u8> {
        let mut rom = vec![0u8; 0x8000];
        // LDA #$42, STA $700000, BRA -2
        rom[..8].copy_from_slice(&[0xA9, 0x42, 0x8F, 0x00, 0x00, 0x70, 0x80, 0xFE]);
        let header = 0x7FC0;
        rom[header..header + 4].copy_from_slice(b"TEST");
        rom[header + 0x15] = 0x20; // LoROM
        rom[header + 0x18] = 3; // 1KB << 3, 8KB of save RAM
        rom[header + 0x1C..header + 0x20].copy_from_slice(&[0xFF, 0xFF, 0x00, 0x00]);
        rom[0x7FFC..0x7FFE].copy_from_slice(&[0x00, 0x80]); // reset to $8000
        rom
    }

    #[test]
    fn saves() {
        let mut snes = Snes::new(&rom_with_save()).unwrap();
        assert_eq!(snes.save_ram().len(), 8 * 1024);
        snes.run_frame();
        assert_eq!(snes.save_ram()[0], 0x42, "the game should have saved");

        let save = snes.save_ram().to_vec();
        let mut fresh = Snes::new(&rom_with_save()).unwrap();
        fresh.load_save_ram(&save).unwrap();
        assert_eq!(fresh.save_ram()[0], 0x42);
        assert!(
            fresh.load_save_ram(&[0; 10]).is_err(),
            "a save of the wrong size should be rejected"
        );
    }

    #[test]
    fn hdma_can_be_turned_on_during_a_frame() {
        let mut hardware = Snes::new(&rom_with_save()).unwrap().hardware;
        // a table at $7E1000, which sets the backdrop's fixed color on 2
        // lines, then ends
        hardware.wram[0x1000..0x1006].copy_from_slice(&[0x01, 0x21, 0x01, 0x22, 0x00, 0x00]);
        for (register, value) in [
            (0x4310, 0x00), // a byte at a time
            (0x4311, 0x32),
            (0x4314, 0x7E),
        ] {
            hardware.write_dma_register(register, value);
        }
        // off at the start of the frame, then set up by hand, as Street
        // Fighter II does, so the next line reads the table's first entry
        hardware.init_hdma();
        for (register, value) in [(0x4318, 0x00), (0x4319, 0x10), (0x431A, 0x01)] {
            hardware.write_dma_register(register, value);
        }
        hardware.write_cpu_register(0x420C, 0x02);
        let mut addresses = Vec::new();
        for _ in 0..5 {
            hardware.run_hdma();
            addresses.push(hardware.channels[1].table_address);
        }
        assert_eq!(addresses, [0x1001, 0x1003, 0x1005, 0x1005, 0x1005]);
        assert!(hardware.channels[1].hdma_done);
    }
}
