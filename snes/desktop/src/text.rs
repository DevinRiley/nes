//! A picture to draw the home screen on, with text in an 8x8 pixel font.

use font8x8::{BASIC_FONTS, UnicodeFonts};

/// Each of the font's pixels is drawn this many pixels square
const FONT_SCALE: usize = 2;
/// The size of each character, in pixels
pub const CHAR_SIZE: usize = 8 * FONT_SCALE;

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

    /// Sets a pixel, if it's in the picture.
    pub fn set(&mut self, x: usize, y: usize, color: u32) {
        if x < self.width && y < self.height {
            self.pixels[y * self.width + x] = color;
        }
    }

    pub fn rect(&mut self, x: usize, y: usize, width: usize, height: usize, color: u32) {
        for py in y..y + height {
            for px in x..x + width {
                self.set(px, py, color);
            }
        }
    }

    /// Draws text with its top left at x and y, leaving out what doesn't
    /// fit. Characters the font doesn't have are drawn as question marks.
    pub fn text(&mut self, x: usize, y: usize, text: &str, color: u32) {
        for (i, c) in text.chars().enumerate() {
            let left = x + i * CHAR_SIZE;
            let rows = BASIC_FONTS.get(c).or(BASIC_FONTS.get('?'));
            for (row, bits) in rows.into_iter().flatten().enumerate() {
                for column in 0..8 {
                    // the font's lowest bit is the leftmost pixel
                    if bits >> column & 1 != 0 {
                        let (px, py) = (left + column * FONT_SCALE, y + row * FONT_SCALE);
                        self.rect(px, py, FONT_SCALE, FONT_SCALE, color);
                    }
                }
            }
        }
    }

    /// Draws text centered in the picture.
    pub fn centered(&mut self, y: usize, text: &str, color: u32) {
        let width = text.chars().count() * CHAR_SIZE;
        self.text(self.width.saturating_sub(width) / 2, y, text, color);
    }
}

/// Cuts text to a number of characters, ending it with dots.
pub fn shorten(text: &str, length: usize) -> String {
    if text.chars().count() <= length {
        return text.to_string();
    }
    text.chars().take(length - 3).chain("...".chars()).collect()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn draws_characters_the_right_way_round() {
        // an L's upright is on its left, and its foot at the bottom
        let mut canvas = Canvas::new(CHAR_SIZE, CHAR_SIZE);
        canvas.text(0, 0, "L", 1);
        let lit =
            |x: usize, y: usize| canvas.pixels[y * FONT_SCALE * CHAR_SIZE + x * FONT_SCALE] == 1;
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
