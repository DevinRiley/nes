//! The keyboard, as controller 1.

use minifb::{Key, Window};
use snes::buttons;

/// The same layout as the browser version's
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

/// The buttons held down, as snes::buttons ORed together.
pub fn buttons(window: &Window) -> u16 {
    KEYS.iter()
        .filter(|(key, _)| window.is_key_down(*key))
        .fold(0, |pressed, (_, button)| pressed | button)
}
