//! A picture to draw the home screen on, with text in an 8x8 pixel font.

use font8x8::{BASIC_FONTS, UnicodeFonts};

/// The size of each character, in pixels.
pub const CHAR_SIZE: usize = 8;

/// RGB pixels, a line at a time.
pub struct Canvas {
    pub pixels: Vec<u32>,
    pub width: usize,
    pub height: usize,
}

impl Canvas {
    pub fn new(width: usize, height: usize) -> Canvas {
        Canvas {
            pixels: vec![0; width * height],
            width,
            height,
        }
    }

    pub fn fill(&mut self, color: u32) {
        self.pixels.fill(color);
    }

    /// Draws text with its top left at x and y, leaving out what doesn't
    /// fit. Characters the font doesn't have are drawn as spaces.
    pub fn text(&mut self, x: usize, y: usize, text: &str, color: u32) {
        for (i, c) in text.chars().enumerate() {
            let left = x + i * CHAR_SIZE;
            let Some(rows) = BASIC_FONTS.get(c) else {
                continue;
            };
            for (row, bits) in rows.iter().enumerate() {
                for column in 0..CHAR_SIZE {
                    // the font's lowest bit is the leftmost pixel
                    let (px, py) = (left + column, y + row);
                    if bits >> column & 1 != 0 && px < self.width && py < self.height {
                        self.pixels[py * self.width + px] = color;
                    }
                }
            }
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn draws_characters_the_right_way_round() {
        // an L's upright is on its left, and its foot at the bottom
        let mut canvas = Canvas::new(8, 8);
        canvas.text(0, 0, "L", 1);
        let lit = |x: usize, y: usize| canvas.pixels[y * 8 + x] == 1;
        let left = (0..8).filter(|&y| lit(1, y) || lit(0, y)).count();
        let right = (0..8).filter(|&y| lit(6, y) || lit(7, y)).count();
        assert!(left > right, "the L's upright should be on the left");
        assert!(
            (0..8).filter(|&x| lit(x, 6)).count() > (0..8).filter(|&x| lit(x, 1)).count(),
            "its foot should be at the bottom"
        );
    }

    #[test]
    fn clips_at_the_edges() {
        let mut canvas = Canvas::new(10, 10);
        canvas.text(6, 6, "WIDE TEXT", 1);
    }
}
