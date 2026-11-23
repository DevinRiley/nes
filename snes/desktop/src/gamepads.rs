//! Gamepads, as controllers 1 and 2, however they're connected.

use gilrs::{Axis, Button, Gilrs};
use snes::buttons;

/// Buttons by where they are
const BUTTONS: [(Button, u16); 12] = [
    (Button::South, buttons::B),
    (Button::East, buttons::A),
    (Button::West, buttons::Y),
    (Button::North, buttons::X),
    (Button::LeftTrigger, buttons::L),
    (Button::RightTrigger, buttons::R),
    (Button::Select, buttons::SELECT),
    (Button::Start, buttons::START),
    (Button::DPadUp, buttons::UP),
    (Button::DPadDown, buttons::DOWN),
    (Button::DPadLeft, buttons::LEFT),
    (Button::DPadRight, buttons::RIGHT),
];

/// How far a stick has to be pushed to count as the D-pad
const STICK: f32 = 0.5;

pub struct Gamepads {
    gilrs: Option<Gilrs>,
    held: [u16; 2],
    /// The buttons pressed since the last update, on either gamepad
    pub just_pressed: u16,
}

impl Gamepads {
    pub fn open() -> Gamepads {
        let gilrs = Gilrs::new()
            .map_err(|err| eprintln!("playing without gamepads: {err}"))
            .ok();
        Gamepads {
            gilrs,
            held: [0; 2],
            just_pressed: 0,
        }
    }

    /// Reads the gamepads, once a frame: the buttons held on the first 2.
    pub fn update(&mut self) -> [u16; 2] {
        let Some(gilrs) = &mut self.gilrs else {
            return [0; 2];
        };
        // reading the events updates the gamepads' state
        while gilrs.next_event().is_some() {}
        let mut held = [0; 2];
        for (held, (_, pad)) in held.iter_mut().zip(gilrs.gamepads()) {
            for (button, bit) in BUTTONS {
                if pad.is_pressed(button) {
                    *held |= bit;
                }
            }
            *held |= stick_buttons(pad.value(Axis::LeftStickX), pad.value(Axis::LeftStickY));
        }
        self.just_pressed = (held[0] & !self.held[0]) | (held[1] & !self.held[1]);
        self.held = held;
        held
    }
}

/// The D-pad buttons a stick is pushed towards. Up is positive.
fn stick_buttons(x: f32, y: f32) -> u16 {
    let mut held = 0;
    if x < -STICK {
        held |= buttons::LEFT;
    }
    if x > STICK {
        held |= buttons::RIGHT;
    }
    if y > STICK {
        held |= buttons::UP;
    }
    if y < -STICK {
        held |= buttons::DOWN;
    }
    held
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn sticks_are_the_d_pad() {
        assert_eq!(stick_buttons(0.0, 0.3), 0);
        assert_eq!(stick_buttons(-1.0, 1.0), buttons::LEFT | buttons::UP);
        assert_eq!(stick_buttons(0.9, -0.9), buttons::RIGHT | buttons::DOWN);
    }
}
