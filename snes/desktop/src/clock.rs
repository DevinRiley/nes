//! Paces the game at the SNES's speed. Sleeping always takes a little
//! longer than asked, so frames are kept to a schedule, rather than a time
//! apart, which would add up to running slow, and the sound running out.

use std::time::{Duration, Instant};

/// The SNES's frame rate: its master clock, over 1364 clocks a line and 262
/// lines
const FRAME_RATE: f64 = 21_477_272.0 / (1364.0 * 262.0);

/// The most frames to run at once, catching up. Further behind than that,
/// after a long stall, the schedule starts over.
const MOST_AT_ONCE: u32 = 3;

pub struct FrameClock {
    /// When the next frame's due
    next: Instant,
}

impl FrameClock {
    pub fn new() -> FrameClock {
        FrameClock {
            next: Instant::now(),
        }
    }

    /// Sleeps until a frame's due, returning how many are: usually 1, and
    /// more after a stall.
    pub fn wait(&mut self) -> u32 {
        let now = Instant::now();
        if self.next > now {
            std::thread::sleep(self.next - now);
        }
        self.due(Instant::now())
    }

    /// How many frames are due, at least 1, moving the schedule past them.
    fn due(&mut self, now: Instant) -> u32 {
        let frame = Duration::from_secs_f64(1.0 / FRAME_RATE);
        let behind = now.saturating_duration_since(self.next);
        let due = 1 + (behind.as_secs_f64() * FRAME_RATE) as u32;
        if due > MOST_AT_ONCE {
            self.next = now + frame;
            return 1;
        }
        self.next += frame * due;
        due
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn late_frames_dont_slow_the_game() {
        // every frame 2ms late, as sleeping can be
        let start = Instant::now();
        let mut clock = FrameClock { next: start };
        let mut frames = 0;
        while clock.next < start + Duration::from_secs(10) {
            frames += clock.due(clock.next + Duration::from_millis(2));
        }
        assert_eq!(frames, (10.0 * FRAME_RATE) as u32 + 1);
    }

    #[test]
    fn catches_up_after_short_stalls_only() {
        let start = Instant::now();
        let mut clock = FrameClock { next: start };
        assert_eq!(clock.due(start + Duration::from_millis(40)), 3);
        let later = start + Duration::from_secs(5);
        assert_eq!(clock.due(later), 1, "a long stall isn't made up");
        assert!(clock.next > later);
    }
}
