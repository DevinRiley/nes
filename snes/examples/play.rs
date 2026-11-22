//! Plays a game in a window, with the keyboard as controller 1:
//!
//! ```sh
//! cargo run --release --example play -- game.sfc
//! ```
//!
//! The arrow keys move, X is A, Z is B, S is X, A is Y, Q and W are L and
//! R, Enter is Start, and right Shift is Select. Escape quits. The
//! window's title shows how long the emulator takes to run each frame.
//!
//! SCALE chooses the window's size, as a multiple of the SNES's picture,
//! e.g. SCALE=4. It's 3 otherwise.

use cpal::traits::{DeviceTrait, HostTrait, StreamTrait};
use minifb::{Key, ScaleMode, Window, WindowOptions};
use snes::{Snes, buttons, ppu};
use std::collections::VecDeque;
use std::sync::{Arc, Mutex};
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

/// The SNES's sound comes out at 32kHz.
const SNES_RATE: f64 = 32000.0;

/// How much sound to keep queued, in seconds: enough that a slow frame
/// doesn't run out, and little enough that it doesn't lag behind.
const QUEUED: f64 = 0.06;

/// Plays the SNES's sound through the computer's, converting it to the
/// computer's sample rate. The emulator and the sound card run on different
/// clocks, so it plays the sound a little faster or slower, by under a
/// percent, to keep the queue from filling up or running out.
struct Audio {
    _stream: cpal::Stream,
    /// Stereo samples waiting to be played, left then right
    queue: Arc<Mutex<VecDeque<f32>>>,
    rate: f64,
    /// How far between the last 2 SNES samples the next one is
    position: f64,
    previous: [f32; 2],
}

impl Audio {
    fn new() -> Result<Audio, String> {
        let device = cpal::default_host()
            .default_output_device()
            .ok_or("no audio output")?;
        let supported = device
            .default_output_config()
            .map_err(|err| err.to_string())?;
        if supported.sample_format() != cpal::SampleFormat::F32 {
            return Err(format!(
                "unsupported audio format {:?}",
                supported.sample_format()
            ));
        }
        let config: cpal::StreamConfig = supported.into();
        let channels = config.channels as usize;
        let rate = config.sample_rate as f64;

        let queue = Arc::new(Mutex::new(VecDeque::new()));
        let playing = queue.clone();
        let stream = device
            .build_output_stream(
                config,
                move |data: &mut [f32], _| {
                    let mut queue = playing.lock().unwrap();
                    for frame in data.chunks_mut(channels) {
                        // when the queue runs out, silence
                        let left = queue.pop_front().unwrap_or(0.0);
                        let right = queue.pop_front().unwrap_or(left);
                        for (i, sample) in frame.iter_mut().enumerate() {
                            *sample = match i {
                                0 => left,
                                1 => right,
                                _ => 0.0,
                            };
                        }
                    }
                },
                |err| eprintln!("audio: {err}"),
                None,
            )
            .map_err(|err| err.to_string())?;
        stream.play().map_err(|err| err.to_string())?;
        Ok(Audio {
            _stream: stream,
            queue,
            rate,
            position: 0.0,
            previous: [0.0; 2],
        })
    }

    /// Queues the SNES's samples, stereo at 32kHz, converted to the sound
    /// card's rate.
    fn queue(&mut self, samples: &[i16]) {
        let mut queue = self.queue.lock().unwrap();
        let queued = queue.len() as f64 / 2.0 / self.rate;
        // play faster when too much is queued, and slower when too little
        let adjust = (1.0 + (queued - QUEUED) / QUEUED * 0.005).clamp(0.995, 1.005);
        let step = SNES_RATE / self.rate * adjust;

        for pair in samples.as_chunks::<2>().0 {
            let next = [pair[0] as f32 / 32768.0, pair[1] as f32 / 32768.0];
            // output samples between the previous SNES sample and this one
            while self.position < 1.0 {
                for side in 0..2 {
                    let p = self.previous[side];
                    queue.push_back(p + (next[side] - p) * self.position as f32);
                }
                self.position += step;
            }
            self.position -= 1.0;
            self.previous = next;
        }

        // if the emulator has run ahead, drop the oldest, rather than lag
        let limit = (QUEUED * 4.0 * self.rate) as usize * 2;
        while queue.len() > limit {
            queue.pop_front();
        }
    }
}

fn main() {
    let path = std::env::args().nth(1).unwrap_or_else(|| {
        eprintln!("usage: play game.sfc");
        std::process::exit(2);
    });
    let rom = std::fs::read(&path).unwrap_or_else(|err| panic!("reading {path}: {err}"));
    let mut snes = Snes::new(&rom).unwrap_or_else(|err| panic!("{err}"));
    let title = snes.hardware.cartridge.title.clone();

    let mut audio = Audio::new()
        .map_err(|err| eprintln!("playing without sound: {err}"))
        .ok();
    let mut samples = Vec::new();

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

        samples.clear();
        snes.take_audio(&mut samples);
        if let Some(audio) = &mut audio {
            audio.queue(&samples);
        }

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
