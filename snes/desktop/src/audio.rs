//! Plays the SNES's sound through the computer's, converting it to the
//! computer's sample rate. The emulator and the sound card run on different
//! clocks, so it plays the sound a little faster or slower, by under a
//! percent, to keep the queue from filling up or running out.

use cpal::traits::{DeviceTrait, HostTrait, StreamTrait};
use std::collections::VecDeque;
use std::sync::{Arc, Mutex};

/// The SNES's sound comes out at 32kHz.
const SNES_RATE: f64 = 32000.0;

/// How much sound to keep queued, in seconds: enough that a slow frame
/// doesn't run out, and little enough that it doesn't lag behind.
const QUEUED: f64 = 0.06;

pub struct Audio {
    _stream: cpal::Stream,
    /// Stereo samples waiting to be played, left then right
    queue: Arc<Mutex<VecDeque<f32>>>,
    rate: f64,
    /// How far between the last 2 SNES samples the next one is
    position: f64,
    previous: [f32; 2],
}

impl Audio {
    /// Opens the computer's default audio output.
    pub fn open() -> Result<Audio, String> {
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
    pub fn play(&mut self, samples: &[i16]) {
        let mut queue = self.queue.lock().unwrap();
        if queue.is_empty() {
            // starting, or after running out, with some in hand
            queue.extend(std::iter::repeat_n(0.0, (QUEUED * self.rate) as usize * 2));
        }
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

    /// Drops what's queued, and goes quiet, when a game ends.
    pub fn clear(&mut self) {
        self.queue.lock().unwrap().clear();
        self.previous = [0.0; 2];
    }
}
