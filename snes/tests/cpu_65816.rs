//! Runs the CPU against the SingleStepTests 65816 tests: for every opcode,
//! 10,000 tests in each of native and emulation mode, each the CPU's state
//! before and after one instruction, with every bus cycle in between.
//!
//! They're 2.6GB, too big for the repository, so they're downloaded into
//! testdata/65816, which this skips without. Download them with:
//!
//! ```sh
//! cd snes/testdata/65816
//! for f in $(curl -s https://api.github.com/repos/SingleStepTests/65816/contents/v1 | grep -o '"name": "[^"]*json"' | cut -d'"' -f4); do
//!     curl -sO https://raw.githubusercontent.com/SingleStepTests/65816/main/v1/$f
//! done
//! ```
//!
//! Run them with optimizations, which makes them much faster:
//!
//! ```sh
//! cargo test --release --test cpu_65816 -- --nocapture
//! ```
//!
//! OPCODES chooses some opcodes' tests, e.g. OPCODES=a9,ad.

use serde_json::Value;
use snes::cpu::{Bus, Cpu};
use std::collections::HashMap;
use std::path::{Path, PathBuf};
use std::sync::Mutex;
use std::sync::atomic::{AtomicUsize, Ordering};

/// What happened on one cycle.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
enum Cycle {
    Read(u32, u8),
    Write(u32, u8),
    Idle,
}

/// A bus with 16MB of RAM, the tests' setup, which records each cycle.
#[derive(Default)]
struct TestBus {
    ram: HashMap<u32, u8>,
    cycles: Vec<Cycle>,
}

impl Bus for TestBus {
    fn read(&mut self, address: u32) -> u8 {
        let value = *self.ram.get(&address).unwrap_or(&0);
        self.cycles.push(Cycle::Read(address, value));
        value
    }

    fn write(&mut self, address: u32, value: u8) {
        self.ram.insert(address, value);
        self.cycles.push(Cycle::Write(address, value));
    }

    fn idle(&mut self) {
        self.cycles.push(Cycle::Idle);
    }
}

fn number(state: &Value, key: &str) -> u64 {
    state[key]
        .as_u64()
        .unwrap_or_else(|| panic!("no {key} in the test"))
}

fn cpu_state(state: &Value) -> Cpu {
    Cpu {
        a: number(state, "a") as u16,
        x: number(state, "x") as u16,
        y: number(state, "y") as u16,
        s: number(state, "s") as u16,
        d: number(state, "d") as u16,
        pc: number(state, "pc") as u16,
        pbr: number(state, "pbr") as u8,
        dbr: number(state, "dbr") as u8,
        p: number(state, "p") as u8,
        e: number(state, "e") != 0,
        ..Cpu::default()
    }
}

fn ram(state: &Value) -> Vec<(u32, u8)> {
    state["ram"]
        .as_array()
        .unwrap()
        .iter()
        .map(|pair| {
            (
                pair[0].as_u64().unwrap() as u32,
                pair[1].as_u64().unwrap() as u8,
            )
        })
        .collect()
}

/// The expected cycles. A cycle is a memory access if VDA, VPA, or VPB is
/// active, and otherwise an idle one.
fn expected_cycles(test: &Value) -> Vec<Cycle> {
    test["cycles"]
        .as_array()
        .unwrap()
        .iter()
        .map(|cycle| {
            let address = cycle[0].as_u64().unwrap_or(0) as u32;
            let value = cycle[1].as_u64().unwrap_or(0) as u8;
            let pins = cycle[2].as_str().unwrap().as_bytes();
            if pins[0] == b'-' && pins[1] == b'-' && pins[2] == b'-' {
                Cycle::Idle
            } else if pins[3] == b'w' {
                Cycle::Write(address, value)
            } else {
                Cycle::Read(address, value)
            }
        })
        .collect()
}

/// Runs a test, returning what was different, if anything.
fn run(test: &Value) -> Option<String> {
    let mut cpu = cpu_state(&test["initial"]);
    // in emulation mode, the stack is in page 1, but the tests can start
    // with it anywhere
    if cpu.e {
        cpu.s = 0x0100 | (cpu.s & 0xFF);
    }
    let mut bus = TestBus::default();
    for (address, value) in ram(&test["initial"]) {
        bus.ram.insert(address, value);
    }

    // a block move runs once for each byte it copies
    let start = cpu.pc;
    let opcode = bus.ram[&((cpu.pbr as u32) << 16 | cpu.pc as u32)];
    cpu.step(&mut bus);
    while (opcode == 0x44 || opcode == 0x54) && cpu.pc == start && bus.cycles.len() < 100_000 {
        cpu.step(&mut bus);
    }
    // the tests include the first cycle spent waiting after WAI, or
    // stopped after STP, and don't record that the CPU is waiting or
    // stopped
    if opcode == 0xCB || opcode == 0xDB {
        cpu.step(&mut bus);
        cpu.waiting = false;
        cpu.stopped = false;
    }

    let expected = cpu_state(&test["final"]);
    let mut problems = Vec::new();
    if cpu != expected {
        problems.push(format!(
            "registers:\n    got      {cpu:?}\n    expected {expected:?}"
        ));
    }
    for (address, value) in ram(&test["final"]) {
        let got = *bus.ram.get(&address).unwrap_or(&0);
        if got != value {
            problems.push(format!(
                "RAM at {address:06X}: got {got:02X}, expected {value:02X}"
            ));
        }
    }
    let cycles = expected_cycles(test);
    if bus.cycles != cycles {
        problems.push(format!(
            "cycles:\n    got      {:?}\n    expected {:?}",
            bus.cycles, cycles
        ));
    }
    if problems.is_empty() {
        None
    } else {
        Some(problems.join("\n  "))
    }
}

#[test]
fn single_step_tests() {
    let dir = Path::new(env!("CARGO_MANIFEST_DIR")).join("testdata/65816");
    let mut files: Vec<PathBuf> = match std::fs::read_dir(&dir) {
        Ok(entries) => entries
            .map(|entry| entry.unwrap().path())
            .filter(|path| path.extension().is_some_and(|e| e == "json"))
            .collect(),
        Err(_) => {
            eprintln!("skipping: no tests in {}", dir.display());
            return;
        }
    };
    if let Ok(opcodes) = std::env::var("OPCODES") {
        let opcodes: Vec<String> = opcodes
            .split(',')
            .map(|o| o.trim().to_lowercase())
            .collect();
        files.retain(|path| {
            opcodes.iter().any(|o| {
                path.file_name()
                    .unwrap()
                    .to_str()
                    .unwrap()
                    .starts_with(&format!("{o}."))
            })
        });
    }
    files.sort();

    // run the files on every core
    let next = AtomicUsize::new(0);
    let failures = Mutex::new(Vec::new());
    std::thread::scope(|scope| {
        for _ in 0..std::thread::available_parallelism().map_or(4, |n| n.get()) {
            scope.spawn(|| {
                loop {
                    let i = next.fetch_add(1, Ordering::Relaxed);
                    let Some(path) = files.get(i) else { break };
                    let tests: Vec<Value> =
                        serde_json::from_slice(&std::fs::read(path).unwrap()).unwrap();
                    let mut failed = 0;
                    let mut first = None;
                    for test in &tests {
                        if let Some(problem) = run(test) {
                            failed += 1;
                            first.get_or_insert_with(|| {
                                format!("{}:\n  {problem}", test["name"].as_str().unwrap())
                            });
                        }
                    }
                    if let Some(first) = first {
                        let name = path.file_name().unwrap().to_str().unwrap().to_string();
                        failures
                            .lock()
                            .unwrap()
                            .push((name, failed, tests.len(), first));
                    }
                }
            });
        }
    });

    let mut failures = failures.into_inner().unwrap();
    failures.sort();
    for (name, failed, total, first) in &failures {
        println!("{name}: {failed} of {total} failed, e.g. {first}\n");
    }
    println!(
        "{} of {} files passed",
        files.len() - failures.len(),
        files.len()
    );
    assert!(failures.is_empty(), "{} files had failures", failures.len());
}
