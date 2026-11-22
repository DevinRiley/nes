//! Runs a ROM for some frames, and saves the last as a PNG:
//!
//! ```sh
//! cargo run --release --example screenshot -- game.sfc 120 out.png
//! ```
//!
//! BUTTONS holds buttons down on controller 1 the whole time, as a hex
//! value of snes::buttons, e.g. BUTTONS=0500 for down and right.
//!
//! INPUTS presses buttons in turn instead, as frames:buttons steps, e.g.
//! INPUTS=400:0,5:1000,60:0 waits 400 frames, presses Start for 5, then
//! lets go for 60. After the last step, nothing is pressed.
//!
//! EVERY saves every frame from a frame on too, e.g. EVERY=900, as out.png
//! with the frame's number added.
//!
//! WRAM prints bytes of work RAM after each of the last 10 frames, e.g.
//! WRAM=13,14 prints $7E0013 and $7E0014.
//!
//! SCROLL prints BG1-3's scroll after each frame from EVERY on.
//!
//! WAV records the sound of the whole run, e.g. WAV=out.wav.
//!
//! TRACE prints where the CPU is after the last frame, to see where a game
//! is stuck.

use std::fs::File;
use std::io::BufWriter;

fn main() {
    let args: Vec<String> = std::env::args().collect();
    if args.len() != 4 {
        eprintln!("usage: screenshot rom frames out.png");
        std::process::exit(2);
    }
    let rom = std::fs::read(&args[1]).expect("reading the ROM");
    let frames: u32 = args[2].parse().expect("frames should be a number");
    let mut snes = snes::Snes::new(&rom).unwrap_or_else(|err| panic!("{err}"));
    eprintln!(
        "{}: {:?}",
        snes.hardware.cartridge.title, snes.hardware.cartridge.mapping
    );

    if let Ok(buttons) = std::env::var("BUTTONS") {
        snes.set_buttons(
            1,
            u16::from_str_radix(&buttons, 16).expect("BUTTONS should be hex"),
        );
    }
    // the buttons pressed on each frame, from INPUTS
    let mut inputs = Vec::new();
    if let Ok(steps) = std::env::var("INPUTS") {
        for step in steps.split(',') {
            let (count, buttons) = step
                .split_once(':')
                .expect("INPUTS steps should be frames:buttons");
            let buttons = u16::from_str_radix(buttons, 16).expect("buttons should be hex");
            inputs.extend(std::iter::repeat_n(
                buttons,
                count.parse().expect("frames should be a number"),
            ));
        }
    }
    let every: Option<u32> = std::env::var("EVERY")
        .ok()
        .map(|f| f.parse().expect("EVERY should be a frame number"));

    let mut audio = Vec::new();
    for frame in 0..frames {
        if !inputs.is_empty() {
            snes.set_buttons(1, inputs.get(frame as usize).copied().unwrap_or(0));
        }
        snes.run_frame();
        snes.take_audio(&mut audio);
        if let Ok(addresses) = std::env::var("WRAM") {
            // prints bytes of work RAM after each frame
            let values: Vec<String> = addresses
                .split(',')
                .map(|a| {
                    format!(
                        "{:02X}",
                        snes.hardware.wram(usize::from_str_radix(a, 16).unwrap())
                    )
                })
                .collect();
            if frame + 10 >= frames {
                eprintln!("frame {}: {}", frame + 1, values.join(" "));
            }
        }
        if std::env::var("SCROLL").is_ok() && every.is_some_and(|every| frame + 1 >= every) {
            // prints the backgrounds' scroll after each frame
            let scroll: Vec<String> = (0..3)
                .map(|bg| format!("{:?}", snes.hardware.ppu.scroll(bg)))
                .collect();
            eprintln!("frame {}: {}", frame + 1, scroll.join(" "));
        }
        if every.is_some_and(|every| frame + 1 >= every) {
            save(
                &snes,
                &args[3].replace(".png", &format!("{:05}.png", frame + 1)),
            );
        }
    }

    if std::env::var("TRACE").is_ok() {
        for _ in 0..12 {
            let cpu = &snes.cpu;
            eprintln!(
                "{:02X}:{:04X} A={:04X} X={:04X} Y={:04X} P={:02X}",
                cpu.pbr, cpu.pc, cpu.a, cpu.x, cpu.y, cpu.p
            );
            snes.step();
        }
    }
    save(&snes, &args[3]);
    if let Ok(path) = std::env::var("WAV") {
        write_wav(&path, &audio);
    }
}

/// Saves stereo 16-bit sound at 32kHz as a WAV file.
fn write_wav(path: &str, samples: &[i16]) {
    let data = (samples.len() * 2) as u32;
    let mut wav = Vec::with_capacity(44 + data as usize);
    wav.extend_from_slice(b"RIFF");
    wav.extend_from_slice(&(36 + data).to_le_bytes());
    wav.extend_from_slice(b"WAVEfmt ");
    wav.extend_from_slice(&16u32.to_le_bytes());
    wav.extend_from_slice(&1u16.to_le_bytes()); // PCM
    wav.extend_from_slice(&2u16.to_le_bytes()); // stereo
    wav.extend_from_slice(&32000u32.to_le_bytes());
    wav.extend_from_slice(&(32000u32 * 4).to_le_bytes());
    wav.extend_from_slice(&4u16.to_le_bytes());
    wav.extend_from_slice(&16u16.to_le_bytes());
    wav.extend_from_slice(b"data");
    wav.extend_from_slice(&data.to_le_bytes());
    for sample in samples {
        wav.extend_from_slice(&sample.to_le_bytes());
    }
    std::fs::write(path, wav).expect("writing the WAV");
}

/// Saves the picture as a PNG. High resolution frames are saved at 512
/// pixels wide, and the others at 256.
fn save(snes: &snes::Snes, path: &str) {
    let (frame, height, hires) = snes.frame();
    let (width, step) = if hires { (512, 1) } else { (256, 2) };
    let mut pixels = Vec::with_capacity(width * height * 3);
    for y in 0..height {
        for x in 0..width {
            let rgb = frame[y * snes::ppu::WIDTH + x * step];
            pixels.extend_from_slice(&[(rgb >> 16) as u8, (rgb >> 8) as u8, rgb as u8]);
        }
    }
    let file = BufWriter::new(File::create(path).expect("creating the PNG"));
    let mut encoder = png::Encoder::new(file, width as u32, height as u32);
    encoder.set_color(png::ColorType::Rgb);
    encoder
        .write_header()
        .unwrap()
        .write_image_data(&pixels)
        .unwrap();
}
