//! Plays a game in a window, with the keyboard as controller 1:
//!
//! ```sh
//! cargo run --release --example play -- game.sfc
//! ```
//!
//! The arrow keys move, X is A, Z is B, S is X, A is Y, Q and W are L and
//! R, Enter is Start, and right Shift is Select. Escape quits. There's no
//! sound yet. The window's title shows how long the emulator takes to run
//! each frame.
//!
//! SCALE chooses the window's size, as a multiple of the SNES's picture,
//! e.g. SCALE=4. It's 3 otherwise.

use minifb::{Key, ScaleMode, Window, WindowOptions};
use snes::{Snes, buttons, ppu};
use std::time::{Duration, Instant};

const KEYS: [(Key, u16); 12] = [
    (Key::Up, buttons::UP),
    (Key::Down, buttons::DOWN),
    (Key::Left, buttons::LEFT),
    (Key::Right, buttons::RIGHT),
    (Key::X, buttons::A),
    (Key::Z, buttons::B),
    (Key::S, buttons::X),
    (Key::A, buttons::Y),
    (Key::Q, buttons::L),
    (Key::W, buttons::R),
    (Key::Enter, buttons::START),
    (Key::RightShift, buttons::SELECT),
];

fn main() {
    let path = std::env::args().nth(1).unwrap_or_else(|| {
        eprintln!("usage: play game.sfc");
        std::process::exit(2);
    });
    let rom = std::fs::read(&path).unwrap_or_else(|err| panic!("reading {path}: {err}"));
    let mut snes = Snes::new(&rom).unwrap_or_else(|err| panic!("{err}"));
    let title = snes.hardware.cartridge.title.clone();

    let scale: usize = std::env::var("SCALE")
        .ok()
        .and_then(|s| s.parse().ok())
        .unwrap_or(3);
    let options = WindowOptions {
        resize: true,
        scale_mode: ScaleMode::Stretch,
        ..WindowOptions::default()
    };
    let mut window = Window::new(&title, 256 * scale, 224 * scale, options)
        .unwrap_or_else(|err| panic!("opening a window: {err}"));
    window.set_target_fps(60);

    let mut emulating = Duration::ZERO;
    let mut frames = 0;
    let mut second = Instant::now();
    while window.is_open() && !window.is_key_down(Key::Escape) {
        let mut pressed = 0;
        for (key, button) in KEYS {
            if window.is_key_down(key) {
                pressed |= button;
            }
        }
        snes.set_buttons(1, pressed);

        let start = Instant::now();
        snes.run_frame();
        emulating += start.elapsed();
        frames += 1;

        // the frame is always 512 pixels wide, which the window stretches
        let (frame, height, _) = snes.frame();
        window
            .update_with_buffer(&frame[..ppu::WIDTH * height], ppu::WIDTH, height)
            .unwrap();

        if second.elapsed() >= Duration::from_secs(1) {
            let ms = emulating.as_secs_f64() * 1000.0 / frames as f64;
            window.set_title(&format!("{title} - {frames} fps, {ms:.1} ms/frame"));
            emulating = Duration::ZERO;
            frames = 0;
            second = Instant::now();
        }
    }
}
