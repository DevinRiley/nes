//! The emulator's interface for the browser, built into WebAssembly with
//! wasm-bindgen. The page loads a ROM into an Emulator, runs it a frame at a
//! time, and reads the picture and sound it made. The picture stays in the
//! WebAssembly module's memory, where the page reads it without a copy.

mod picture;

use picture::Picture;
use snes::{Snes, buttons};
use wasm_bindgen::prelude::*;

/// A controller's buttons, as Emulator::set_buttons takes them. wasm-bindgen
/// needs them as numbers, which are checked against the emulator's below.
#[wasm_bindgen]
#[derive(Clone, Copy)]
pub enum Button {
    B = 0x8000,
    Y = 0x4000,
    Select = 0x2000,
    Start = 0x1000,
    Up = 0x0800,
    Down = 0x0400,
    Left = 0x0200,
    Right = 0x0100,
    A = 0x0080,
    X = 0x0040,
    L = 0x0020,
    R = 0x0010,
}

const _: () = assert!(
    Button::B as u16 == buttons::B
        && Button::Y as u16 == buttons::Y
        && Button::Select as u16 == buttons::SELECT
        && Button::Start as u16 == buttons::START
        && Button::Up as u16 == buttons::UP
        && Button::Down as u16 == buttons::DOWN
        && Button::Left as u16 == buttons::LEFT
        && Button::Right as u16 == buttons::RIGHT
        && Button::A as u16 == buttons::A
        && Button::X as u16 == buttons::X
        && Button::L as u16 == buttons::L
        && Button::R as u16 == buttons::R,
    "Button's values should match snes::buttons"
);

/// The rate of the sound the emulator makes, in samples per second.
#[wasm_bindgen(js_name = sampleRate)]
pub fn sample_rate() -> u32 {
    32000
}

#[wasm_bindgen]
pub struct Emulator {
    snes: Snes,
    picture: Picture,
    audio: Vec<i16>,
}

#[wasm_bindgen]
impl Emulator {
    /// Loads a ROM, failing if it isn't an SNES game.
    #[wasm_bindgen(constructor)]
    pub fn new(rom: &[u8]) -> Result<Emulator, JsError> {
        let snes = Snes::new(rom).map_err(|err| JsError::new(&err))?;
        Ok(Emulator {
            snes,
            picture: Picture::default(),
            audio: Vec::new(),
        })
    }

    /// The game's title, from its header.
    #[wasm_bindgen(getter)]
    pub fn title(&self) -> String {
        self.snes.hardware.cartridge.title.clone()
    }

    /// Sets which buttons are down on controller 1 or 2, as Buttons ORed
    /// together.
    #[wasm_bindgen(js_name = setButtons)]
    pub fn set_buttons(&mut self, controller: usize, buttons: u16) {
        self.snes.set_buttons(controller, buttons);
    }

    /// Runs a frame, and makes its picture ready to read.
    #[wasm_bindgen(js_name = runFrame)]
    pub fn run_frame(&mut self) {
        self.snes.run_frame();
        let (frame, height, hires) = self.snes.frame();
        self.picture.update(frame, height, hires);
    }

    /// The picture's size: 256 or 512 pixels wide, and 224 or 239 high.
    #[wasm_bindgen(getter)]
    pub fn width(&self) -> usize {
        self.picture.width
    }

    #[wasm_bindgen(getter)]
    pub fn height(&self) -> usize {
        self.picture.height
    }

    /// Where the picture is in the module's memory, as RGBA bytes, a line
    /// at a time.
    #[wasm_bindgen(getter)]
    pub fn pixels(&self) -> *const u8 {
        self.picture.rgba.as_ptr()
    }

    /// A copy of the game's save, the cartridge's battery backed RAM. It's
    /// empty for games without one.
    #[wasm_bindgen(js_name = saveRam)]
    pub fn save_ram(&self) -> Vec<u8> {
        self.snes.save_ram().to_vec()
    }

    /// Loads the game's save, before running any frames.
    #[wasm_bindgen(js_name = loadSaveRam)]
    pub fn load_save_ram(&mut self, data: &[u8]) -> Result<(), JsError> {
        self.snes
            .load_save_ram(data)
            .map_err(|err| JsError::new(&err))
    }

    /// The sound made since the last call, as 16-bit stereo samples, left
    /// then right, at sampleRate().
    #[wasm_bindgen(js_name = takeAudio)]
    pub fn take_audio(&mut self) -> Vec<i16> {
        self.audio.clear();
        self.snes.take_audio(&mut self.audio);
        self.audio.clone()
    }
}
