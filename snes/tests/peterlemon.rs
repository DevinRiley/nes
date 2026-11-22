//! Runs PeterLemon's SNES test ROMs, and compares their pictures with the
//! screenshots that come with them. The CPU tests draw a table of PASS or
//! FAIL, and the others draw known pictures with the PPU's features:
//! background modes, HDMA, windows, mosaic, and Mode 7.
//!
//! They have no license, so they're downloaded into testdata/peterlemon,
//! which this skips without, from https://github.com/PeterLemon/SNES. Each
//! ROM goes in testdata/peterlemon, and its screenshot, the PNG of the same
//! name next to it, in testdata/peterlemon/reference.

use snes::Snes;
use snes::buttons;
use std::path::Path;

/// A test ROM, and how to run it to get the picture in its screenshot.
struct Test {
    name: &'static str,
    frames: u32,
    /// Buttons held down, for the tests that use the controller
    buttons: u16,
    /// Lines the screenshot has above ours, if it starts earlier
    skip_lines: usize,
}

const fn test(name: &'static str, frames: u32) -> Test {
    Test {
        name,
        frames,
        buttons: 0,
        skip_lines: 0,
    }
}

const TESTS: &[Test] = &[
    test("HelloWorld", 180),
    test("8x8BG1Map2BPP32x328PAL", 180),
    test("8x8BG2Map2BPP32x328PAL", 180),
    test("8x8BG3Map2BPP32x328PAL", 180),
    test("8x8BG4Map2BPP32x328PAL", 180),
    test("8x8BGMap4BPP32x328PAL", 180),
    test("8x8BGMapTileFlip", 180),
    test("BANKHiROMFastROM", 180),
    test("BANKHiROMSlowROM", 180),
    test("BANKLoROMFastROM", 180),
    test("BANKLoROMSlowROM", 180),
    test("BANKWRAM", 180),
    test("CPUADC", 120),
    test("CPUAND", 120),
    test("CPUASL", 120),
    test("CPUBIT", 120),
    test("CPUBRA", 120),
    test("CPUCMP", 120),
    test("CPUDEC", 120),
    test("CPUEOR", 120),
    test("CPUINC", 120),
    test("CPUJMP", 120),
    test("CPULDR", 120),
    test("CPULSR", 120),
    test("CPUMOV", 120),
    test("CPUORA", 120),
    test("CPUPHL", 120),
    test("CPUPSR", 120),
    test("CPURET", 120),
    test("CPUROL", 120),
    test("CPUROR", 120),
    test("CPUSBC", 120),
    test("CPUSTR", 120),
    test("CPUTRN", 120),
    test("DQ128PerTileRow", 180),
    test("GreenSpace", 180),
    test("HiColor128PerTileRow", 180),
    test("HiColor3840", 180),
    test("HiColor575Myst", 180),
    test("HiColor64PerTileRow", 180),
    Test {
        skip_lines: 1,
        ..test("HiColor1241DLair", 180)
    },
    test("Mode7HDMA", 180),
    test("PlotLineMode7", 180),
    test("PlotPixelMode7", 180),
    test("RGB_24bits_palette_color_test_chart128PerTileRow", 180),
    test("RGB_24bits_palette_color_test_chart64PerTileRow", 180),
    test("RedSpace9BitHDMA", 180),
    test("Rings", 180),
    test("WindowHDMA", 180),
    test("lenna128PerTileRow", 180),
    test("lenna64PerTileRow", 180),
    test("mandrill128PerTileRow", 180),
    test("mandrill64PerTileRow", 180),
    // tests of the sound CPU, through its boot ROM and ports
    test("SPC700DEC", 1000),
    test("SPC700INC", 1000),
    // the screen is white while a button is down
    Test {
        buttons: buttons::B,
        ..test("ControllerLatency", 60)
    },
    // the mosaic grows every 8 frames while R is down
    Test {
        buttons: buttons::R,
        ..test("MosaicMode3", 144)
    },
];

/// Whether two 8-bit color channels match, allowing for emulators
/// converting 5-bit colors to 8 bits differently.
fn near(a: u8, b: u8) -> bool {
    a.abs_diff(b) <= 12
}

fn load_png(path: &Path) -> (Vec<u8>, usize, usize, usize) {
    let decoder = png::Decoder::new(std::io::BufReader::new(std::fs::File::open(path).unwrap()));
    let mut reader = decoder.read_info().unwrap();
    let mut pixels = vec![0; reader.output_buffer_size().unwrap()];
    let info = reader.next_frame(&mut pixels).unwrap();
    let channels = info.color_type.samples();
    (pixels, info.width as usize, info.height as usize, channels)
}

/// Runs a test, returning how many pixels differ from its screenshot.
fn run(dir: &Path, test: &Test) -> usize {
    let rom = std::fs::read(dir.join(format!("{}.sfc", test.name))).unwrap();
    let mut snes = Snes::new(&rom).unwrap();
    snes.set_buttons(1, test.buttons);
    for _ in 0..test.frames {
        snes.run_frame();
    }

    let (want, width, height, channels) =
        load_png(&dir.join("reference").join(format!("{}.png", test.name)));
    let (frame, lines, _) = snes.frame();
    let mut differ = 0;
    for y in 0..lines.min(height - test.skip_lines) {
        for x in 0..width.min(256) {
            let rgb = frame[y * snes::ppu::WIDTH + 2 * x];
            let i = ((y + test.skip_lines) * width + x) * channels;
            let got = [(rgb >> 16) as u8, (rgb >> 8) as u8, rgb as u8];
            if (0..3).any(|c| !near(got[c], want[i + c])) {
                differ += 1;
            }
        }
    }
    differ
}

#[test]
fn test_roms() {
    let dir = Path::new(env!("CARGO_MANIFEST_DIR")).join("testdata/peterlemon");
    if !dir.join("reference").exists() {
        eprintln!("skipping: no test ROMs in {}", dir.display());
        return;
    }
    let mut failures = Vec::new();
    for test in TESTS {
        let differ = run(&dir, test);
        if differ > 0 {
            failures.push(format!("{}: {differ} pixels differ", test.name));
        }
    }
    assert!(
        failures.is_empty(),
        "{} of {} differ from their screenshots:\n{}",
        failures.len(),
        TESTS.len(),
        failures.join("\n")
    );
}
