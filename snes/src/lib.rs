//! A Super Nintendo emulator.

// emulators index several arrays in step, which reads better as indexes
#![allow(clippy::needless_range_loop)]

pub mod apu;
pub mod cartridge;
pub mod cpu;
pub mod dsp;
pub mod output;
pub mod ppu;
pub mod snes;
pub mod spc700;
pub mod state;

pub use snes::{Snes, buttons};
