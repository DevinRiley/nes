//! The home screen: the ROMs in a directory, to choose one to play.

use crate::text::{CHAR_SIZE, Canvas, shorten};
use std::path::{Path, PathBuf};

/// The logo, as a PNG, which is this many times its pixel art's size
const LOGO: &[u8] = include_bytes!("../../../images/super-relax-turbo-logo-hd-3x.png");
const LOGO_SCALE: usize = 3;

// Colors, from the web page, which are the logo's
const NIGHT: u32 = 0x12000C;
const PLUM: u32 = 0x2A0D24;
const PINK: u32 = 0xFF2A5A;
const CREAM: u32 = 0xFFF0D0;
const MUTED: u32 = 0xBCC2DA;
const WHITE: u32 = 0xFFFFFF;
const BLACK: u32 = 0x000000;

/// The picture's size: twice the SNES's, so the logo fits at its pixel
/// art's size
pub const WIDTH: usize = 512;
pub const HEIGHT: usize = 448;

const LOGO_TOP: usize = 20;
const CONSOLE_TOP: usize = 228;
const LIST_TOP: usize = 262;
const ROW_HEIGHT: usize = 24;
/// Games shown at once
const ROWS: usize = 6;
const MESSAGE_TOP: usize = 420;

pub struct Menu {
    dir: PathBuf,
    roms: Vec<PathBuf>,
    selected: usize,
    /// Why there's nothing to choose, or a ROM didn't start
    pub message: Option<String>,
    /// Everything that doesn't change
    background: Canvas,
}

impl Menu {
    pub fn new(dir: impl Into<PathBuf>) -> Menu {
        Menu {
            dir: dir.into(),
            roms: Vec::new(),
            selected: 0,
            message: None,
            background: background(),
        }
    }

    /// Lists the .sfc and .smc files in the directory again, as they might
    /// have changed.
    pub fn refresh(&mut self) {
        self.message = None;
        self.roms = match std::fs::read_dir(&self.dir) {
            Ok(entries) => entries
                .filter_map(|entry| entry.ok().map(|entry| entry.path()))
                .filter(|path| is_rom(path))
                .collect(),
            Err(_) => Vec::new(),
        };
        self.roms
            .sort_by_key(|path| path.to_string_lossy().to_lowercase());
        if self.roms.is_empty() {
            self.message = Some(format!("No .sfc or .smc files in {}/", self.dir.display()));
        }
        self.move_by(0);
    }

    /// Moves the selection up or down the list, staying on it.
    pub fn move_by(&mut self, by: isize) {
        let last = self.roms.len().saturating_sub(1);
        self.selected = self.selected.saturating_add_signed(by).min(last);
    }

    /// The selected ROM, if there are any.
    pub fn selected(&self) -> Option<&Path> {
        self.roms.get(self.selected).map(PathBuf::as_path)
    }

    pub fn draw(&self, canvas: &mut Canvas) {
        canvas.pixels.copy_from_slice(&self.background.pixels);

        // the part of the list around the selection
        let first = self
            .selected
            .saturating_sub(ROWS / 2)
            .min(self.roms.len().saturating_sub(ROWS));
        for (i, path) in self.roms.iter().enumerate().skip(first).take(ROWS) {
            let y = LIST_TOP + (i - first) * ROW_HEIGHT;
            let name = shorten(&path.file_stem().unwrap_or_default().to_string_lossy(), 26);
            if i == self.selected {
                // like the web page's buttons, with an outline and a shadow
                let (left, width) = (32, WIDTH - 64);
                canvas.rect(left + 4, y, width, ROW_HEIGHT, BLACK);
                canvas.rect(left, y - 4, width, ROW_HEIGHT, BLACK);
                canvas.rect(left + 2, y - 2, width - 4, ROW_HEIGHT - 4, PINK);
                canvas.centered(y, &name, WHITE);
            } else {
                canvas.centered(y, &name, MUTED);
            }
        }
        if first > 0 {
            canvas.text(WIDTH - 24, LIST_TOP, "^", MUTED);
        }
        if first + ROWS < self.roms.len() {
            canvas.text(WIDTH - 24, LIST_TOP + (ROWS - 1) * ROW_HEIGHT, "v", MUTED);
        }

        // under the list, or in place of it
        if let Some(message) = &self.message {
            let empty = self.roms.is_empty();
            let y = if empty {
                LIST_TOP + ROW_HEIGHT
            } else {
                MESSAGE_TOP
            };
            canvas.centered(y, &shorten(message, WIDTH / CHAR_SIZE), PINK);
        }
    }
}

/// Draws what doesn't change: the web page's glow, the logo, and the
/// console's name.
fn background() -> Canvas {
    let mut canvas = Canvas::new(WIDTH, HEIGHT);
    for y in 0..HEIGHT {
        for x in 0..WIDTH {
            let dx = (x as f64 / WIDTH as f64 - 0.5) / 0.5;
            let dy = (y as f64 / HEIGHT as f64 - 0.35) / 0.65;
            canvas.set(x, y, mix(PLUM, NIGHT, (dx.hypot(dy) / 0.99).min(1.0)));
        }
    }
    draw_logo(&mut canvas);
    canvas.centered(CONSOLE_TOP, "Super Nintendo", CREAM);
    canvas
}

/// Draws the logo, at its pixel art's size, centered at the top.
fn draw_logo(canvas: &mut Canvas) {
    let mut reader = png::Decoder::new(std::io::Cursor::new(LOGO))
        .read_info()
        .expect("the logo's a PNG");
    let mut data = vec![
        0;
        reader
            .output_buffer_size()
            .expect("the logo fits in memory")
    ];
    let info = reader.next_frame(&mut data).expect("the logo's a PNG");
    let (width, height) = (
        info.width as usize / LOGO_SCALE,
        info.height as usize / LOGO_SCALE,
    );
    for y in 0..height {
        for x in 0..width {
            // red, green, blue, and alpha
            let at = y * LOGO_SCALE * info.line_size + x * LOGO_SCALE * 4;
            if data[at + 3] == 0xFF {
                let color = u32::from_be_bytes([0, data[at], data[at + 1], data[at + 2]]);
                canvas.set((WIDTH - width) / 2 + x, LOGO_TOP + y, color);
            }
        }
    }
}

/// A color part way from one to another.
fn mix(from: u32, to: u32, t: f64) -> u32 {
    let channel = |shift: u32| {
        let (a, b) = ((from >> shift & 0xFF) as f64, (to >> shift & 0xFF) as f64);
        ((a + (b - a) * t).round() as u32) << shift
    };
    channel(16) | channel(8) | channel(0)
}

fn is_rom(path: &Path) -> bool {
    let extension = path.extension().map(|e| e.to_string_lossy().to_lowercase());
    path.is_file() && matches!(extension.as_deref(), Some("sfc" | "smc"))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn lists_roms_sorted_and_moves_within_them() {
        let dir = std::env::temp_dir().join(format!("snes-menu-test-{}", std::process::id()));
        std::fs::create_dir_all(dir.join("folder.sfc")).unwrap();
        for name in ["b.sfc", "A.SMC", "notes.txt"] {
            std::fs::write(dir.join(name), b"").unwrap();
        }
        let mut menu = Menu::new(&dir);
        menu.refresh();
        let names: Vec<_> = menu
            .roms
            .iter()
            .map(|p| p.file_name().unwrap().to_string_lossy().into_owned())
            .collect();
        assert_eq!(names, ["A.SMC", "b.sfc"]);
        assert!(menu.message.is_none());

        menu.move_by(-1);
        assert_eq!(menu.selected().unwrap().file_name().unwrap(), "A.SMC");
        menu.move_by(5);
        assert_eq!(menu.selected().unwrap().file_name().unwrap(), "b.sfc");
        std::fs::remove_dir_all(dir).unwrap();
    }

    #[test]
    fn says_when_there_are_no_roms() {
        let mut menu = Menu::new("/nowhere/at/all");
        menu.refresh();
        assert!(menu.selected().is_none());
        assert!(menu.message.is_some());
        menu.draw(&mut Canvas::new(WIDTH, HEIGHT));
    }

    #[test]
    fn shows_the_selection() {
        let mut menu = Menu::new("roms");
        menu.roms = (0..10)
            .map(|i| format!("A Game With A Very Long Name Indeed {i}.sfc").into())
            .collect();
        let mut canvas = Canvas::new(WIDTH, HEIGHT);
        for (selected, row) in [(0, 0), (5, 3), (9, 5)] {
            menu.selected = selected;
            menu.draw(&mut canvas);
            let pink: Vec<usize> = (0..ROWS)
                .filter(|row| {
                    canvas.pixels[(LIST_TOP + row * ROW_HEIGHT - 2) * WIDTH + WIDTH / 2] == PINK
                })
                .collect();
            assert_eq!(pink, [row]);
        }

        // MENU_PNG saves a picture of it, to look at
        if let Ok(dir) = std::env::var("MENU_PNG") {
            let mut real = Menu::new("../roms");
            real.refresh();
            real.draw(&mut canvas);
            let file = std::fs::File::create(Path::new(&dir).join("snes-menu.png")).unwrap();
            let mut encoder = png::Encoder::new(file, WIDTH as u32, HEIGHT as u32);
            encoder.set_color(png::ColorType::Rgb);
            let rgb: Vec<u8> = canvas
                .pixels
                .iter()
                .flat_map(|p| p.to_be_bytes()[1..].to_vec())
                .collect();
            encoder
                .write_header()
                .unwrap()
                .write_image_data(&rgb)
                .unwrap();
        }
    }
}
