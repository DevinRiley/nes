//! A game being played: the emulator, its save, and how fast it's
//! keeping up.

use crate::audio::Audio;
use crate::save::SaveFile;
use snes::{Snes, ppu};
use std::path::Path;
use std::time::{Duration, Instant};

pub struct Game {
    snes: Snes,
    pub title: String,
    save: Option<SaveFile>,
    samples: Vec<i16>,
    picture: Vec<u32>,

    /// How long the emulator has taken over frames, for the stats
    emulating: Duration,
    frames: u32,
    since: Instant,
}

impl Game {
    pub fn open(path: &Path) -> Result<Game, String> {
        let rom = std::fs::read(path).map_err(|err| format!("{}: {err}", path.display()))?;
        let mut snes = Snes::new(&rom)?;
        let save = SaveFile::load(path, &mut snes);
        let title = match snes.hardware.cartridge.title.trim() {
            "" => path
                .file_stem()
                .unwrap_or_default()
                .to_string_lossy()
                .into_owned(),
            title => title.to_string(),
        };
        Ok(Game {
            snes,
            title,
            save,
            samples: Vec::new(),
            picture: Vec::new(),
            emulating: Duration::ZERO,
            frames: 0,
            since: Instant::now(),
        })
    }

    /// Runs a frame, with the buttons held on each controller, and plays its
    /// sound.
    pub fn run_frame(&mut self, buttons: [u16; 2], audio: Option<&mut Audio>) {
        self.snes.set_buttons(1, buttons[0]);
        self.snes.set_buttons(2, buttons[1]);
        let start = Instant::now();
        self.snes.run_frame();
        self.emulating += start.elapsed();
        self.frames += 1;

        if let Some(save) = &mut self.save {
            save.frame_ran(&self.snes);
        }

        self.samples.clear();
        self.snes.take_audio(&mut self.samples);
        if let Some(audio) = audio {
            audio.play(&self.samples);
        }
    }

    /// Ends the game, storing its save.
    pub fn close(&mut self) {
        if let Some(save) = &mut self.save {
            save.store_if_changed(&self.snes);
        }
    }

    /// The last frame's picture, in the shape it's shown: 512 pixels wide,
    /// and twice as many lines high as the SNES drew, each there twice.
    pub fn picture(&mut self) -> (&[u32], usize) {
        let (frame, height, _) = self.snes.frame();
        double_lines(&frame[..ppu::WIDTH * height], &mut self.picture);
        (&self.picture, 2 * height)
    }

    /// Frames a second, and milliseconds a frame, once a second has passed
    /// since they were last taken.
    pub fn take_stats(&mut self) -> Option<(u32, f64)> {
        if self.since.elapsed() < Duration::from_secs(1) {
            return None;
        }
        let stats = (
            self.frames,
            self.emulating.as_secs_f64() * 1000.0 / self.frames.max(1) as f64,
        );
        self.emulating = Duration::ZERO;
        self.frames = 0;
        self.since = Instant::now();
        Some(stats)
    }
}

/// Puts each line of a picture, 512 pixels wide, in another twice.
fn double_lines(from: &[u32], to: &mut Vec<u32>) {
    to.clear();
    for line in from.as_chunks::<{ ppu::WIDTH }>().0 {
        to.extend_from_slice(line);
        to.extend_from_slice(line);
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn lines_are_shown_twice() {
        let picture: Vec<u32> = (0..2 * ppu::WIDTH as u32).collect();
        let mut doubled = vec![7; 3];
        double_lines(&picture, &mut doubled);
        assert_eq!(doubled.len(), 4 * ppu::WIDTH);
        for (line, from) in [0, 0, 1, 1].into_iter().enumerate() {
            assert_eq!(
                doubled[line * ppu::WIDTH..][..ppu::WIDTH],
                picture[from * ppu::WIDTH..][..ppu::WIDTH]
            );
        }
    }
}
