//! Checks that saving and loading states works for netplay's rollback:
//! runs a game with changing inputs, saves, runs on, loads, and runs the
//! same frames again, which have to end up exactly the same, drawn or
//! headless. It runs Super Mario World from roms/, or a test ROM from
//! testdata/peterlemon, whichever's there.

use snes::Snes;
use std::path::Path;

/// Games to try, in order, from snes/
const ROMS: [&str; 2] = [
    "roms/super_mario_world.sfc",
    "testdata/peterlemon/StarWars.sfc",
];

fn load_rom() -> Option<Vec<u8>> {
    let dir = Path::new(env!("CARGO_MANIFEST_DIR"));
    ROMS.iter()
        .find_map(|rom| std::fs::read(dir.join(rom)).ok())
}

/// Buttons that change every few frames, so the game's doing something.
fn input(frame: u32) -> u16 {
    [0, 0x1000, 0x0100, 0x8100, 0x0080, 0x0200][(frame / 7 % 6) as usize]
}

/// Runs frames, drawn or headless, from a frame number, for its inputs.
fn run(snes: &mut Snes, from: u32, frames: u32, headless: bool) {
    for frame in from..from + frames {
        snes.set_buttons(1, input(frame));
        snes.set_buttons(2, input(frame + 3));
        if headless {
            snes.run_frame_headless();
        } else {
            snes.run_frame();
        }
    }
}

fn picture(snes: &Snes) -> Vec<u32> {
    snes.frame().0.to_vec()
}

#[test]
fn rolling_back_gives_the_same_results() {
    let Some(rom) = load_rom() else {
        eprintln!("skipping: no ROM to run");
        return;
    };
    let mut snes = Snes::new(&rom).unwrap();
    run(&mut snes, 0, 600, false);
    let saved = snes.save_state();
    let mut audio = Vec::new();
    snes.take_audio(&mut audio);

    // the frames after the save, the first time
    run(&mut snes, 600, 90, false);
    let expected = snes.save_state().checksum();
    let expected_picture = picture(&snes);
    assert_ne!(saved.checksum(), expected, "the game should have changed");

    // again, from the saved state
    snes.load_state(&saved);
    assert_eq!(
        snes.save_state().checksum(),
        saved.checksum(),
        "loading should restore the state"
    );
    run(&mut snes, 600, 90, false);
    assert_eq!(
        snes.save_state().checksum(),
        expected,
        "running again should end the same"
    );
    assert!(
        picture(&snes) == expected_picture,
        "and draw the same picture"
    );

    // and headless, but for the last frame
    snes.load_state(&saved);
    snes.take_audio(&mut audio);
    audio.clear();
    run(&mut snes, 600, 89, true);
    snes.take_audio(&mut audio);
    assert!(audio.is_empty(), "headless frames shouldn't make sound");
    run(&mut snes, 689, 1, false);
    assert_eq!(
        snes.save_state().checksum(),
        expected,
        "headless frames should end the same"
    );
    assert!(
        picture(&snes) == expected_picture,
        "and draw the same last picture"
    );
}

#[test]
fn two_consoles_stay_the_same() {
    let Some(rom) = load_rom() else {
        eprintln!("skipping: no ROM to run");
        return;
    };
    let mut consoles = [Snes::new(&rom).unwrap(), Snes::new(&rom).unwrap()];
    for snes in &mut consoles {
        run(snes, 0, 900, false);
    }
    assert_eq!(
        consoles[0].save_state().checksum(),
        consoles[1].save_state().checksum()
    );
}

#[test]
fn loading_keeps_the_picture() {
    let Some(rom) = load_rom() else {
        eprintln!("skipping: no ROM to run");
        return;
    };
    let mut snes = Snes::new(&rom).unwrap();
    let start = snes.save_state();
    run(&mut snes, 0, 600, false);
    let shown = picture(&snes);
    snes.load_state(&start);
    assert!(
        picture(&snes) == shown,
        "loading a state shouldn't change the picture being shown"
    );
}
