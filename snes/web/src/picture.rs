//! Converts the emulator's picture into RGBA bytes, which a canvas can draw.

use snes::ppu;

/// A frame's picture, as RGBA, at the size it should be shown: 512 pixels
/// wide if any line is high resolution, and 256 otherwise.
pub struct Picture {
    pub rgba: Vec<u8>,
    pub width: usize,
    pub height: usize,
}

impl Default for Picture {
    fn default() -> Picture {
        Picture {
            rgba: vec![0; ppu::WIDTH * ppu::HEIGHT * 4],
            width: 256,
            height: 224,
        }
    }
}

impl Picture {
    /// Converts the emulator's frame: 512 pixels wide, each RGB, where
    /// lines that aren't high resolution have each pixel twice.
    pub fn update(&mut self, frame: &[u32], height: usize, hires: bool) {
        let (width, step) = if hires { (512, 1) } else { (256, 2) };
        self.width = width;
        self.height = height;
        let mut out = 0;
        for line in frame.as_chunks::<{ ppu::WIDTH }>().0.iter().take(height) {
            for &rgb in line.iter().step_by(step) {
                self.rgba[out..out + 4].copy_from_slice(&[
                    (rgb >> 16) as u8,
                    (rgb >> 8) as u8,
                    rgb as u8,
                    0xFF,
                ]);
                out += 4;
            }
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn halves_low_resolution_lines() {
        let mut frame = vec![0u32; ppu::WIDTH * ppu::HEIGHT];
        frame[0] = 0x112233;
        frame[1] = 0x112233;
        frame[2] = 0x445566;
        let mut picture = Picture::default();
        picture.update(&frame, 224, false);
        assert_eq!((picture.width, picture.height), (256, 224));
        assert_eq!(
            &picture.rgba[..8],
            &[0x11, 0x22, 0x33, 0xFF, 0x44, 0x55, 0x66, 0xFF]
        );
    }
}
