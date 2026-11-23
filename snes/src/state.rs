//! Saving and loading the console's state, which netplay does every frame,
//! to roll back to when a guess about the other player's input was wrong,
//! and then runs frames again, headless, faster, as nobody sees them.

use crate::snes::Snes;

/// The console's state: everything but the ROM, which states share, and
/// the picture and sound it's made.
#[derive(Clone)]
pub struct State(Snes);

impl Snes {
    pub fn save_state(&self) -> State {
        State(self.clone())
    }

    /// Loads a state, keeping the picture and sound the console last made.
    pub fn load_state(&mut self, state: &State) {
        let frame = std::mem::take(&mut self.hardware.ppu.frame);
        let audio = std::mem::take(&mut self.hardware.apu.bus.dsp.output);
        *self = state.0.clone();
        self.hardware.ppu.frame = frame;
        self.hardware.apu.bus.dsp.output = audio;
    }

    /// Runs a frame without drawing it, or keeping its sound, which the
    /// game can't tell from running it normally.
    pub fn run_frame_headless(&mut self) {
        self.set_headless(true);
        self.run_frame();
        self.set_headless(false);
    }

    fn set_headless(&mut self, headless: bool) {
        self.hardware.ppu.headless = headless;
        self.hardware.apu.bus.dsp.headless = headless;
    }
}

impl State {
    /// A checksum of the state, to compare with another console's: their
    /// memory, and the CPU's registers, which any difference between them
    /// soon shows up in.
    pub fn checksum(&self) -> u32 {
        let snes = &self.0;
        let hardware = &snes.hardware;
        let ppu = &hardware.ppu;
        let cpu = &snes.cpu;
        let mut hash = Fnv::default();
        for register in [cpu.a, cpu.x, cpu.y, cpu.s, cpu.d, cpu.pc] {
            hash.write(&register.to_le_bytes());
        }
        hash.write(&[cpu.pbr, cpu.dbr, cpu.p, cpu.e as u8]);
        hash.write(&hardware.wram[..]);
        for word in ppu.vram.iter() {
            hash.write(&word.to_le_bytes());
        }
        for color in ppu.cgram {
            hash.write(&color.to_le_bytes());
        }
        hash.write(&ppu.oam);
        hash.write(&hardware.apu.bus.ram[..]);
        hash.write(&hardware.apu.bus.dsp.registers);
        hash.write(&hardware.cartridge.sram);
        hash.0
    }
}

/// The FNV-1a hash, which is simple, and plenty for telling states apart.
struct Fnv(u32);

impl Default for Fnv {
    fn default() -> Fnv {
        Fnv(0x811C_9DC5)
    }
}

impl Fnv {
    fn write(&mut self, bytes: &[u8]) {
        for &byte in bytes {
            self.0 = (self.0 ^ byte as u32).wrapping_mul(0x0100_0193);
        }
    }
}
