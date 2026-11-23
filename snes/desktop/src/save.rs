//! Keeps a game's save in a file next to its ROM, with the extension .sav,
//! as other emulators do. Games save by writing to the cartridge's RAM at
//! any time, so it's checked about once a second, and when the game ends.

use snes::Snes;
use std::path::{Path, PathBuf};

/// How often to check whether the game's saved, in frames
const CHECK_FRAMES: u32 = 60;

pub struct SaveFile {
    path: PathBuf,
    /// What was last loaded or stored, to tell when it changes
    stored: Vec<u8>,
    frames: u32,
}

impl SaveFile {
    /// Loads a game's save into the console, if the cartridge has save RAM,
    /// returning None if it doesn't.
    pub fn load(rom_path: &Path, snes: &mut Snes) -> Option<SaveFile> {
        if snes.save_ram().is_empty() {
            return None;
        }
        let path = rom_path.with_extension("sav");
        match std::fs::read(&path) {
            Ok(data) => {
                if let Err(err) = snes.load_save_ram(&data) {
                    eprintln!("loading {}: {err}", path.display());
                }
            }
            Err(err) if err.kind() == std::io::ErrorKind::NotFound => {}
            Err(err) => eprintln!("loading {}: {err}", path.display()),
        }
        Some(SaveFile {
            path,
            stored: snes.save_ram().to_vec(),
            frames: 0,
        })
    }

    /// Counts a frame, checking every so often whether the game saved.
    pub fn frame_ran(&mut self, snes: &Snes) {
        self.frames += 1;
        if self.frames.is_multiple_of(CHECK_FRAMES) {
            self.store_if_changed(snes);
        }
    }

    /// Writes the save, if it's changed, to a temporary file first, then
    /// renamed over the last, so a crash while writing can't lose it.
    pub fn store_if_changed(&mut self, snes: &Snes) {
        let ram = snes.save_ram();
        if ram == self.stored {
            return;
        }
        let temporary = self.path.with_extension("sav.tmp");
        if let Err(err) =
            std::fs::write(&temporary, ram).and_then(|()| std::fs::rename(&temporary, &self.path))
        {
            eprintln!("saving {}: {err}", self.path.display());
            return;
        }
        self.stored = ram.to_vec();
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
        rom[0x7FC0..0x7FC4].copy_from_slice(b"TEST");
        rom[0x7FD5] = 0x20; // LoROM
        rom[0x7FD8] = 3; // 8KB of save RAM
        rom[0x7FDC..0x7FE0].copy_from_slice(&[0xFF, 0xFF, 0x00, 0x00]);
        rom[0x7FFC..0x7FFE].copy_from_slice(&[0x00, 0x80]);
        rom
    }

    #[test]
    fn stores_and_loads_saves() {
        let dir = std::env::temp_dir().join(format!("snes-save-test-{}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        let rom_path = dir.join("Game (USA).sfc");

        let mut snes = Snes::new(&rom_with_save()).unwrap();
        let mut save = SaveFile::load(&rom_path, &mut snes).expect("the game has save RAM");
        snes.run_frame();
        save.store_if_changed(&snes);
        let stored = std::fs::read(dir.join("Game (USA).sav")).unwrap();
        assert_eq!((stored.len(), stored[0]), (8 * 1024, 0x42));

        let mut fresh = Snes::new(&rom_with_save()).unwrap();
        SaveFile::load(&rom_path, &mut fresh).unwrap();
        assert_eq!(fresh.save_ram()[0], 0x42, "the save should load");
        std::fs::remove_dir_all(dir).unwrap();
    }
}
