//! The sound system: the SPC700, its 64KB of RAM, its timers, and the DSP
//! that mixes the sound, which runs on a clock of its own. The main CPU
//! talks to it through 4 ports, each a byte each way.
//!
//! At power on, the SPC700 runs a 64 byte boot ROM, which tells the main
//! CPU it's ready by writing $AA and $BB to the first 2 ports, then copies
//! code and data the main CPU sends through the ports into RAM, and runs
//! it.
//!
//! The DSP doesn't make sound yet: its registers keep what's written to
//! them.
//!
//! See: https://snes.nesdev.org/wiki/S-SMP and
//! https://problemkaputt.de/fullsnes.htm#snesapumaincpucommunicationport

use crate::spc700::{self, Spc700};

/// The boot ROM, which the SPC700 runs at power on, at $FFC0-$FFFF.
const IPL_ROM: [u8; 64] = [
    0xCD, 0xEF, 0xBD, 0xE8, 0x00, 0xC6, 0x1D, 0xD0, 0xFC, 0x8F, 0xAA, 0xF4, 0x8F, 0xBB, 0xF5,
    0x78, //
    0xCC, 0xF4, 0xD0, 0xFB, 0x2F, 0x19, 0xEB, 0xF4, 0xD0, 0xFC, 0x7E, 0xF4, 0xD0, 0x0B, 0xE4,
    0xF5, //
    0xCB, 0xF4, 0xD7, 0x00, 0xFC, 0xD0, 0xF3, 0xAB, 0x01, 0x10, 0xEF, 0x7E, 0xF4, 0x10, 0xEB,
    0xBA, //
    0xF6, 0xDA, 0x00, 0xBA, 0xF4, 0xC4, 0xF4, 0xDD, 0x5D, 0xD0, 0xDB, 0x1F, 0x00, 0x00, 0xC0, 0xFF,
];

/// The SPC700 runs at 1.024MHz, and the main CPU's master clock at about
/// 21.477MHz.
pub const SPC_HZ: u64 = 1_024_000;
pub const MASTER_HZ: u64 = 21_477_272;

/// A timer counts up to a target, and each time it gets there, adds 1 to a
/// 4-bit counter the SPC700 reads. Timers 0 and 1 count at 8kHz, and timer
/// 2 at 64kHz.
#[derive(Clone, Copy, Default)]
struct Timer {
    enabled: bool,
    /// 0 counts to 256
    target: u8,
    /// Cycles until the next count
    divider: u8,
    count: u8,
    output: u8,
}

/// Everything the SPC700 reaches through its bus.
pub struct ApuBus {
    ram: Box<[u8; 0x10000]>,
    pub dsp_registers: [u8; 128],
    dsp_address: u8,
    /// Whether the boot ROM is at $FFC0-$FFFF, or RAM
    ipl_enabled: bool,
    timers: [Timer; 3],
    /// The ports: what the main CPU wrote, and what the SPC700 wrote
    pub from_cpu: [u8; 4],
    pub to_cpu: [u8; 4],
    test: u8,
    /// SPC700 cycles since power on
    pub cycles: u64,
}

impl ApuBus {
    fn new() -> ApuBus {
        ApuBus {
            ram: Box::new([0; 0x10000]),
            dsp_registers: [0; 128],
            dsp_address: 0,
            ipl_enabled: true,
            timers: [Timer::default(); 3],
            from_cpu: [0; 4],
            to_cpu: [0; 4],
            test: 0x0A,
            cycles: 0,
        }
    }

    /// Runs the timers for a cycle.
    fn tick(&mut self) {
        self.cycles += 1;
        for (i, timer) in self.timers.iter_mut().enumerate() {
            timer.divider += 1;
            let period = if i == 2 { 16 } else { 128 };
            if timer.divider < period {
                continue;
            }
            timer.divider = 0;
            if !timer.enabled {
                continue;
            }
            timer.count = timer.count.wrapping_add(1);
            if timer.count == timer.target {
                timer.count = 0;
                timer.output = (timer.output + 1) & 0x0F;
            }
        }
    }

    fn read_register(&mut self, address: u16) -> u8 {
        match address {
            0xF0 | 0xF1 | 0xFA..=0xFC => 0,
            0xF2 => self.dsp_address,
            0xF3 => self.dsp_registers[(self.dsp_address & 0x7F) as usize],
            0xF4..=0xF7 => self.from_cpu[(address - 0xF4) as usize],
            0xFD..=0xFF => {
                // reading a timer's counter clears it
                let timer = &mut self.timers[(address - 0xFD) as usize];
                let value = timer.output;
                timer.output = 0;
                value
            }
            _ => self.ram[address as usize],
        }
    }

    fn write_register(&mut self, address: u16, value: u8) {
        match address {
            0xF0 => self.test = value,
            0xF1 => {
                for (i, timer) in self.timers.iter_mut().enumerate() {
                    let enable = value & (1 << i) != 0;
                    // starting a timer starts its counts over
                    if enable && !timer.enabled {
                        timer.count = 0;
                        timer.output = 0;
                    }
                    timer.enabled = enable;
                }
                if value & 0x10 != 0 {
                    self.from_cpu[0] = 0;
                    self.from_cpu[1] = 0;
                }
                if value & 0x20 != 0 {
                    self.from_cpu[2] = 0;
                    self.from_cpu[3] = 0;
                }
                self.ipl_enabled = value & 0x80 != 0;
            }
            0xF2 => self.dsp_address = value,
            0xF3 => {
                // $80-$FF are read-only mirrors
                if self.dsp_address < 0x80 {
                    self.dsp_registers[self.dsp_address as usize] = value;
                }
            }
            0xF4..=0xF7 => self.to_cpu[(address - 0xF4) as usize] = value,
            0xFA..=0xFC => self.timers[(address - 0xFA) as usize].target = value,
            _ => {}
        }
    }
}

impl spc700::Bus for ApuBus {
    fn read(&mut self, address: u16) -> u8 {
        self.tick();
        match address {
            0x00F0..=0x00FF => self.read_register(address),
            0xFFC0..=0xFFFF if self.ipl_enabled => IPL_ROM[(address - 0xFFC0) as usize],
            _ => self.ram[address as usize],
        }
    }

    fn write(&mut self, address: u16, value: u8) {
        self.tick();
        // writes to the registers also write the RAM underneath, as do
        // writes to the boot ROM
        if (0xF0..=0xFF).contains(&address) {
            self.write_register(address, value);
        }
        self.ram[address as usize] = value;
    }

    fn idle(&mut self) {
        self.tick();
    }
}

pub struct Apu {
    pub spc: Spc700,
    pub bus: ApuBus,
}

impl Default for Apu {
    fn default() -> Apu {
        // the reset vector, at the end of the boot ROM, points at its start
        let spc = Spc700 {
            pc: 0xFFC0,
            ..Spc700::default()
        };
        Apu {
            spc,
            bus: ApuBus::new(),
        }
    }
}

impl Apu {
    /// Runs the SPC700 until it's done some cycles since power on.
    pub fn run_to(&mut self, cycles: u64) {
        while self.bus.cycles < cycles {
            self.spc.step(&mut self.bus);
        }
    }
}
