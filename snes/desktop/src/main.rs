//! Plays SNES games in a window, with gamepads, the second as controller 2,
//! or the keyboard as controller 1:
//!
//! ```sh
//! cargo run --release -p snes-desktop -- [--roms dir] [game.sfc]
//! ```
//!
//! It starts on a home screen listing the ROMs in the roms directory, or
//! straight into a game given on the command line. The arrow keys move, X
//! is A, Z is B, S is X, A is Y, Q and W are L and R, Enter is Start, and
//! right Shift is Select. Escape goes back to the home screen, and there,
//! quits. The window's title shows how long the emulator takes to run each
//! frame.
//!
//! SCALE chooses the window's size, as a multiple of the SNES's picture,
//! e.g. SCALE=4. It's 3 otherwise.

mod audio;
mod clock;
mod game;
mod gamepads;
mod keys;
mod menu;
mod save;
mod text;

use audio::Audio;
use clock::FrameClock;
use game::Game;
use gamepads::Gamepads;
use menu::Menu;
use minifb::{Key, KeyRepeat, ScaleMode, Window, WindowOptions};
use snes::{buttons, ppu};
use std::path::PathBuf;
use text::Canvas;

const HOME_TITLE: &str = "Super Nintendo";

/// What the window's showing
enum Screen {
    Home,
    /// Boxed, as a game is much bigger than the home screen
    Playing(Box<Game>),
}

struct Args {
    roms: PathBuf,
    game: Option<PathBuf>,
}

fn parse_args() -> Args {
    let mut args = Args {
        roms: PathBuf::from("roms"),
        game: None,
    };
    let mut given = std::env::args().skip(1);
    while let Some(arg) = given.next() {
        match arg.as_str() {
            "--roms" => args.roms = given.next().map(PathBuf::from).unwrap_or_else(|| usage()),
            _ if arg.starts_with('-') || args.game.is_some() => usage(),
            _ => args.game = Some(PathBuf::from(arg)),
        }
    }
    args
}

fn usage() -> ! {
    eprintln!("usage: snes [--roms dir] [game.sfc]");
    std::process::exit(2);
}

fn main() {
    let args = parse_args();
    let mut audio = Audio::open()
        .map_err(|err| eprintln!("playing without sound: {err}"))
        .ok();
    let mut gamepads = Gamepads::open();
    let mut menu = Menu::new(args.roms);
    menu.refresh();
    let mut screen = match &args.game {
        Some(path) => Screen::Playing(Box::new(Game::open(path).unwrap_or_else(|err| {
            eprintln!("{err}");
            std::process::exit(1);
        }))),
        None => Screen::Home,
    };

    let scale: usize = std::env::var("SCALE")
        .ok()
        .and_then(|s| s.parse().ok())
        .unwrap_or(3);
    let options = WindowOptions {
        resize: true,
        scale_mode: ScaleMode::AspectRatioStretch,
        ..WindowOptions::default()
    };
    let mut window = Window::new(HOME_TITLE, 256 * scale, 224 * scale, options)
        .unwrap_or_else(|err| panic!("opening a window: {err}"));
    // the clock paces it instead
    window.set_target_fps(0);
    if let Screen::Playing(game) = &screen {
        window.set_title(&game.title);
    }

    let mut canvas = Canvas::new(menu::WIDTH, menu::HEIGHT);
    let mut clock = FrameClock::new();
    while window.is_open() {
        let frames = clock.wait();
        let pads = gamepads.update();
        let pad_pressed = |buttons: u16| gamepads.just_pressed & buttons != 0;
        let escape = window.is_key_pressed(Key::Escape, KeyRepeat::No);
        match &mut screen {
            Screen::Home => {
                if escape {
                    break;
                }
                if window.is_key_pressed(Key::Up, KeyRepeat::Yes) || pad_pressed(buttons::UP) {
                    menu.move_by(-1);
                }
                if window.is_key_pressed(Key::Down, KeyRepeat::Yes) || pad_pressed(buttons::DOWN) {
                    menu.move_by(1);
                }
                let chosen = window.is_key_pressed(Key::Enter, KeyRepeat::No)
                    || window.is_key_pressed(Key::X, KeyRepeat::No)
                    || pad_pressed(buttons::A | buttons::B | buttons::START);
                if let Some(path) = menu.selected().filter(|_| chosen) {
                    match Game::open(path) {
                        Ok(game) => {
                            window.set_title(&game.title);
                            screen = Screen::Playing(Box::new(game));
                            window.update();
                            continue;
                        }
                        Err(err) => menu.message = Some(err),
                    }
                }
                menu.draw(&mut canvas);
                window
                    .update_with_buffer(&canvas.pixels, canvas.width, canvas.height)
                    .unwrap();
            }
            Screen::Playing(game) => {
                if escape {
                    game.close();
                    if let Some(audio) = &mut audio {
                        audio.clear();
                    }
                    menu.refresh();
                    window.set_title(HOME_TITLE);
                    screen = Screen::Home;
                    // reads the keys again, or the home screen would see
                    // the same Escape, and quit
                    window.update();
                    continue;
                }
                let held = [keys::buttons(&window) | pads[0], pads[1]];
                for _ in 0..frames {
                    game.run_frame(held, audio.as_mut());
                }
                // the window scales it to fit, keeping its shape
                let (picture, height) = game.picture();
                window
                    .update_with_buffer(picture, ppu::WIDTH, height)
                    .unwrap();
                if let Some((fps, ms)) = game.take_stats() {
                    window.set_title(&format!("{} - {fps} fps, {ms:.1} ms/frame", game.title));
                }
            }
        }
    }

    // closing the window mid-game ends it, storing its save
    if let Screen::Playing(game) = &mut screen {
        game.close();
    }
}
