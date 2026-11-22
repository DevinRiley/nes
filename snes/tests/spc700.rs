//! Runs the SPC700 against the SingleStepTests SPC700 tests: for every
//! opcode, 1,000 tests, each the CPU's state before and after one
//! instruction, with every bus cycle in between.
//!
//! They're 83MB, so they're downloaded into testdata/spc700, which this
//! skips without. Download them with:
//!
//! ```sh
//! cd snes/testdata/spc700
//! for f in $(curl -s https://api.github.com/repos/SingleStepTests/spc700/contents/v1 | grep -o '"name": "[^"]*json"' | cut -d'"' -f4); do
//!     curl -sO https://raw.githubusercontent.com/SingleStepTests/spc700/main/v1/$f
//! done
//! ```
//!
//! OPCODES chooses some opcodes' tests, e.g. OPCODES=e8,c4.

use serde_json::Value;
use snes::spc700::{Bus, Spc700};
use std::collections::HashMap;
use std::path::{Path, PathBuf};

/// What happened on one cycle. A read's value is None when the tests
/// don't record it, for a dummy read.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
enum Cycle {
    Read(u16, Option<u8>),
    Write(u16, u8),
    Idle,
}

#[derive(Default)]
struct TestBus {
    ram: HashMap<u16, u8>,
    cycles: Vec<Cycle>,
}

impl Bus for TestBus {
    fn read(&mut self, address: u16) -> u8 {
        let value = *self.ram.get(&address).unwrap_or(&0);
        self.cycles.push(Cycle::Read(address, Some(value)));
        value
    }

    fn write(&mut self, address: u16, value: u8) {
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

fn cpu_state(state: &Value) -> Spc700 {
    Spc700 {
        a: number(state, "a") as u8,
        x: number(state, "x") as u8,
        y: number(state, "y") as u8,
        sp: number(state, "sp") as u8,
        pc: number(state, "pc") as u16,
        psw: number(state, "psw") as u8,
        stopped: false,
    }
}

fn ram(state: &Value) -> Vec<(u16, u8)> {
    state["ram"]
        .as_array()
        .unwrap()
        .iter()
        .map(|pair| {
            (
                pair[0].as_u64().unwrap() as u16,
                pair[1].as_u64().unwrap() as u8,
            )
        })
        .collect()
}

fn expected_cycles(test: &Value) -> Vec<Cycle> {
    test["cycles"]
        .as_array()
        .unwrap()
        .iter()
        .map(|cycle| {
            let address = cycle[0].as_u64().unwrap_or(0) as u16;
            let value = cycle[1].as_u64().map(|v| v as u8);
            match cycle[2].as_str().unwrap() {
                "read" => Cycle::Read(address, value),
                "write" => Cycle::Write(address, value.unwrap_or(0)),
                _ => Cycle::Idle,
            }
        })
        .collect()
}

/// Runs a test, returning what was different, if anything.
fn run(test: &Value) -> Option<String> {
    let mut cpu = cpu_state(&test["initial"]);
    let mut bus = TestBus::default();
    for (address, value) in ram(&test["initial"]) {
        bus.ram.insert(address, value);
    }
    cpu.step(&mut bus);
    // after SLEEP or STOP, the tests record a few cycles of the stopped
    // CPU, and not that it's stopped
    if cpu.stopped {
        cpu.step(&mut bus);
        cpu.step(&mut bus);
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
                "RAM at {address:04X}: got {got:02X}, expected {value:02X}"
            ));
        }
    }
    // dummy reads' values aren't recorded
    let expected = expected_cycles(test);
    let got: Vec<Cycle> = bus
        .cycles
        .iter()
        .zip(expected.iter().chain(std::iter::repeat(&Cycle::Idle)))
        .map(|(&got, &expected)| match (got, expected) {
            (Cycle::Read(address, _), Cycle::Read(_, None)) => Cycle::Read(address, None),
            _ => got,
        })
        .collect();
    if got != expected {
        problems.push(format!(
            "cycles:\n    got      {got:?}\n    expected {expected:?}"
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
    let dir = Path::new(env!("CARGO_MANIFEST_DIR")).join("testdata/spc700");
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
            opcodes
                .iter()
                .any(|o| path.file_name().unwrap().to_str().unwrap() == format!("{o}.json"))
        });
    }
    files.sort();

    let mut failures = Vec::new();
    for path in &files {
        let tests: Vec<Value> = serde_json::from_slice(&std::fs::read(path).unwrap()).unwrap();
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
            failures.push((
                path.file_name().unwrap().to_str().unwrap().to_string(),
                failed,
                tests.len(),
                first,
            ));
        }
    }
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
