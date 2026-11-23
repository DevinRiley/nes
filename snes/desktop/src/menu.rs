//! The home screen: the ROMs in a directory, to choose one to play.

use crate::text::{CHAR_SIZE, Canvas};
use std::path::{Path, PathBuf};

// Colors, from the web page's logo
const BACKGROUND: u32 = 0x12000C;
const PINK: u32 = 0xFF2A5A;
const CREAM: u32 = 0xFFF0D0;
const MUTED: u32 = 0x8A8296;

/// Lines of the list shown at once, and where they start
const LIST_TOP: usize = 5 * LINE;
const LIST_LINES: usize = 12;
const LINE: usize = 12;

pub struct Menu {
    dir: PathBuf,
    roms: Vec<PathBuf>,
    selected: usize,
    /// Why there's nothing to choose, or a ROM didn't start
    pub message: Option<String>,
}

impl Menu {
    pub fn new(dir: impl Into<PathBuf>) -> Menu {
        Menu {
            dir: dir.into(),
            roms: Vec::new(),
            selected: 0,
            message: None,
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
        canvas.fill(BACKGROUND);
        canvas.text(2 * CHAR_SIZE, 2 * LINE, "SUPER RELAX TURBO", PINK);
        canvas.text(2 * CHAR_SIZE, 3 * LINE, "Choose a game", CREAM);

        // the part of the list around the selection
        let first = self
            .selected
            .saturating_sub(LIST_LINES / 2)
            .min(self.roms.len().saturating_sub(LIST_LINES));
        for (i, path) in self.roms.iter().enumerate().skip(first).take(LIST_LINES) {
            let y = LIST_TOP + (i - first) * LINE;
            let name = path.file_stem().unwrap_or_default().to_string_lossy();
            let name: String = name.chars().take(canvas.width / CHAR_SIZE - 5).collect();
            if i == self.selected {
                canvas.text(2 * CHAR_SIZE, y, ">", PINK);
                canvas.text(4 * CHAR_SIZE, y, &name, CREAM);
            } else {
                canvas.text(4 * CHAR_SIZE, y, &name, MUTED);
            }
        }
        if let Some(message) = &self.message {
            canvas.text(2 * CHAR_SIZE, LIST_TOP + LIST_LINES * LINE, message, PINK);
        }
        canvas.text(
            2 * CHAR_SIZE,
            canvas.height - 2 * LINE,
            "Enter to play, Esc to quit",
            MUTED,
        );
    }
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
        menu.draw(&mut Canvas::new(256, 224));
    }
}
