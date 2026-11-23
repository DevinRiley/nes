//! The DSP makes the SNES's sound: 8 voices, each playing a sample from
//! the sound system's RAM at a pitch, with a volume envelope, mixed in
//! stereo with an echo, at 32kHz.
//!
//! Samples are stored in BRR, blocks of 9 bytes holding 16 4-bit samples
//! with a shift and a filter, which predicts each sample from the last two.
//! Voices play them at any pitch, interpolating between samples with a
//! Gaussian curve. The echo is a delay, stored in the sound RAM, filtered
//! by an 8-tap FIR filter, and fed back into itself.
//!
//! This makes a sample at a time, every 32 SPC700 cycles, rather than
//! running the DSP's steps on the cycles it really does them on, which
//! sounds the same unless a game changes its registers within a sample.
//!
//! See: https://problemkaputt.de/fullsnes.htm#snesapudspbrrsamples and
//! blargg's snes_spc, which pinned down how the DSP works in detail

use crate::output::Output;

// Each voice's registers, at the voice's number times $10, plus these
const VOLL: usize = 0x00;
const VOLR: usize = 0x01;
const PITCHL: usize = 0x02;
const PITCHH: usize = 0x03;
const SRCN: usize = 0x04;
const ADSR1: usize = 0x05;
const ADSR2: usize = 0x06;
const GAIN: usize = 0x07;
const ENVX: usize = 0x08;
const OUTX: usize = 0x09;

// The global registers
const MVOLL: usize = 0x0C;
const MVOLR: usize = 0x1C;
const EVOLL: usize = 0x2C;
const EVOLR: usize = 0x3C;
const KON: usize = 0x4C;
const KOFF: usize = 0x5C;
const FLG: usize = 0x6C;
const ENDX: usize = 0x7C;
const EFB: usize = 0x0D;
const PMON: usize = 0x2D;
const NON: usize = 0x3D;
const EON: usize = 0x4D;
const DIR: usize = 0x5D;
const ESA: usize = 0x6D;
const EDL: usize = 0x7D;
/// The FIR filter's 8 coefficients, at $0F, $1F, ... $7F
const FIR: usize = 0x0F;

/// The Gaussian curve voices interpolate between samples with, as the
/// real chip has it, from fullsnes.
const GAUSS: [i32; 512] = [
    0x000, 0x000, 0x000, 0x000, 0x000, 0x000, 0x000, 0x000, 0x000, 0x000, 0x000, 0x000, 0x000,
    0x000, 0x000, 0x000, 0x001, 0x001, 0x001, 0x001, 0x001, 0x001, 0x001, 0x001, 0x001, 0x001,
    0x001, 0x002, 0x002, 0x002, 0x002, 0x002, 0x002, 0x002, 0x003, 0x003, 0x003, 0x003, 0x003,
    0x004, 0x004, 0x004, 0x004, 0x004, 0x005, 0x005, 0x005, 0x005, 0x006, 0x006, 0x006, 0x006,
    0x007, 0x007, 0x007, 0x008, 0x008, 0x008, 0x009, 0x009, 0x009, 0x00A, 0x00A, 0x00A, 0x00B,
    0x00B, 0x00B, 0x00C, 0x00C, 0x00D, 0x00D, 0x00E, 0x00E, 0x00F, 0x00F, 0x00F, 0x010, 0x010,
    0x011, 0x011, 0x012, 0x013, 0x013, 0x014, 0x014, 0x015, 0x015, 0x016, 0x017, 0x017, 0x018,
    0x018, 0x019, 0x01A, 0x01B, 0x01B, 0x01C, 0x01D, 0x01D, 0x01E, 0x01F, 0x020, 0x020, 0x021,
    0x022, 0x023, 0x024, 0x024, 0x025, 0x026, 0x027, 0x028, 0x029, 0x02A, 0x02B, 0x02C, 0x02D,
    0x02E, 0x02F, 0x030, 0x031, 0x032, 0x033, 0x034, 0x035, 0x036, 0x037, 0x038, 0x03A, 0x03B,
    0x03C, 0x03D, 0x03E, 0x040, 0x041, 0x042, 0x043, 0x045, 0x046, 0x047, 0x049, 0x04A, 0x04C,
    0x04D, 0x04E, 0x050, 0x051, 0x053, 0x054, 0x056, 0x057, 0x059, 0x05A, 0x05C, 0x05E, 0x05F,
    0x061, 0x063, 0x064, 0x066, 0x068, 0x06A, 0x06B, 0x06D, 0x06F, 0x071, 0x073, 0x075, 0x076,
    0x078, 0x07A, 0x07C, 0x07E, 0x080, 0x082, 0x084, 0x086, 0x089, 0x08B, 0x08D, 0x08F, 0x091,
    0x093, 0x096, 0x098, 0x09A, 0x09C, 0x09F, 0x0A1, 0x0A3, 0x0A6, 0x0A8, 0x0AB, 0x0AD, 0x0AF,
    0x0B2, 0x0B4, 0x0B7, 0x0BA, 0x0BC, 0x0BF, 0x0C1, 0x0C4, 0x0C7, 0x0C9, 0x0CC, 0x0CF, 0x0D2,
    0x0D4, 0x0D7, 0x0DA, 0x0DD, 0x0E0, 0x0E3, 0x0E6, 0x0E9, 0x0EC, 0x0EF, 0x0F2, 0x0F5, 0x0F8,
    0x0FB, 0x0FE, 0x101, 0x104, 0x107, 0x10B, 0x10E, 0x111, 0x114, 0x118, 0x11B, 0x11E, 0x122,
    0x125, 0x129, 0x12C, 0x130, 0x133, 0x137, 0x13A, 0x13E, 0x141, 0x145, 0x148, 0x14C, 0x150,
    0x153, 0x157, 0x15B, 0x15F, 0x162, 0x166, 0x16A, 0x16E, 0x172, 0x176, 0x17A, 0x17D, 0x181,
    0x185, 0x189, 0x18D, 0x191, 0x195, 0x19A, 0x19E, 0x1A2, 0x1A6, 0x1AA, 0x1AE, 0x1B2, 0x1B7,
    0x1BB, 0x1BF, 0x1C3, 0x1C8, 0x1CC, 0x1D0, 0x1D5, 0x1D9, 0x1DD, 0x1E2, 0x1E6, 0x1EB, 0x1EF,
    0x1F3, 0x1F8, 0x1FC, 0x201, 0x205, 0x20A, 0x20F, 0x213, 0x218, 0x21C, 0x221, 0x226, 0x22A,
    0x22F, 0x233, 0x238, 0x23D, 0x241, 0x246, 0x24B, 0x250, 0x254, 0x259, 0x25E, 0x263, 0x267,
    0x26C, 0x271, 0x276, 0x27B, 0x280, 0x284, 0x289, 0x28E, 0x293, 0x298, 0x29D, 0x2A2, 0x2A6,
    0x2AB, 0x2B0, 0x2B5, 0x2BA, 0x2BF, 0x2C4, 0x2C9, 0x2CE, 0x2D3, 0x2D8, 0x2DC, 0x2E1, 0x2E6,
    0x2EB, 0x2F0, 0x2F5, 0x2FA, 0x2FF, 0x304, 0x309, 0x30E, 0x313, 0x318, 0x31D, 0x322, 0x326,
    0x32B, 0x330, 0x335, 0x33A, 0x33F, 0x344, 0x349, 0x34E, 0x353, 0x357, 0x35C, 0x361, 0x366,
    0x36B, 0x370, 0x374, 0x379, 0x37E, 0x383, 0x388, 0x38C, 0x391, 0x396, 0x39B, 0x39F, 0x3A4,
    0x3A9, 0x3AD, 0x3B2, 0x3B7, 0x3BB, 0x3C0, 0x3C5, 0x3C9, 0x3CE, 0x3D2, 0x3D7, 0x3DC, 0x3E0,
    0x3E5, 0x3E9, 0x3ED, 0x3F2, 0x3F6, 0x3FB, 0x3FF, 0x403, 0x408, 0x40C, 0x410, 0x415, 0x419,
    0x41D, 0x421, 0x425, 0x42A, 0x42E, 0x432, 0x436, 0x43A, 0x43E, 0x442, 0x446, 0x44A, 0x44E,
    0x452, 0x455, 0x459, 0x45D, 0x461, 0x465, 0x468, 0x46C, 0x470, 0x473, 0x477, 0x47A, 0x47E,
    0x481, 0x485, 0x488, 0x48C, 0x48F, 0x492, 0x496, 0x499, 0x49C, 0x49F, 0x4A2, 0x4A6, 0x4A9,
    0x4AC, 0x4AF, 0x4B2, 0x4B5, 0x4B7, 0x4BA, 0x4BD, 0x4C0, 0x4C3, 0x4C5, 0x4C8, 0x4CB, 0x4CD,
    0x4D0, 0x4D2, 0x4D5, 0x4D7, 0x4D9, 0x4DC, 0x4DE, 0x4E0, 0x4E3, 0x4E5, 0x4E7, 0x4E9, 0x4EB,
    0x4ED, 0x4EF, 0x4F1, 0x4F3, 0x4F5, 0x4F6, 0x4F8, 0x4FA, 0x4FB, 0x4FD, 0x4FF, 0x500, 0x502,
    0x503, 0x504, 0x506, 0x507, 0x508, 0x50A, 0x50B, 0x50C, 0x50D, 0x50E, 0x50F, 0x510, 0x511,
    0x511, 0x512, 0x513, 0x514, 0x514, 0x515, 0x516, 0x516, 0x517, 0x517, 0x517, 0x518, 0x518,
    0x518, 0x518, 0x518, 0x519, 0x519,
];

/// How many samples each envelope and noise rate takes between steps, and
/// how far each is offset in the counter they all share. Rate 0 never
/// steps.
const COUNTER_RANGE: i32 = 2048 * 5 * 3;
const RATES: [i32; 32] = [
    COUNTER_RANGE,
    2048,
    1536,
    1280,
    1024,
    768,
    640,
    512,
    384,
    320,
    256,
    192,
    160,
    128,
    96,
    80,
    64,
    48,
    40,
    32,
    24,
    20,
    16,
    12,
    10,
    8,
    6,
    5,
    4,
    3,
    2,
    1,
];
const RATE_OFFSETS: [i32; 32] = [
    1, 0, 1040, 536, 0, 1040, 536, 0, 1040, 536, 0, 1040, 536, 0, 1040, 536, 0, 1040, 536, 0, 1040,
    536, 0, 1040, 536, 0, 1040, 536, 0, 1040, 0, 0,
];

/// Each voice keeps the last 12 samples it decoded, 4 at a time.
const BUFFER_SIZE: usize = 12;

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
enum Envelope {
    #[default]
    Release,
    Attack,
    Decay,
    Sustain,
}

#[derive(Clone, Copy, Default)]
struct Voice {
    /// Decoded samples, as 16-bit values with the low bit clear
    buffer: [i32; BUFFER_SIZE],
    /// Where the next 4 decoded samples go
    buffer_position: usize,
    /// How far through the buffer the voice is playing: bits 12-13 are
    /// the sample, and bits 4-11 how far between it and the next. Reaching
    /// $4000 decodes the next 4 samples.
    position: i32,
    /// The BRR block being decoded, and where in it
    brr_address: u16,
    brr_offset: u16,
    /// Samples until a newly keyed on voice starts
    kon_delay: u8,
    mode: Envelope,
    /// The envelope's level, 0 to $7FF
    envelope: i32,
    /// The level the envelope would have, between steps
    hidden_envelope: i32,
}

#[derive(Clone)]
pub struct Dsp {
    pub registers: [u8; 128],
    voices: [Voice; 8],
    /// Counts down every sample, timing the envelopes and noise
    counter: i32,
    noise: i32,
    /// KON and KOFF are only read every other sample
    every_other_sample: bool,
    new_kon: u8,
    kon: u8,
    koff: u8,
    /// Where in the echo buffer the echo is, and how long it is
    echo_offset: u16,
    echo_length: u16,
    /// The last 8 samples from the echo buffer, for the FIR filter
    echo_history: [[i32; 2]; 8],
    echo_position: usize,
    /// The samples made since they were last taken, as left and right
    pub output: Output<Vec<i16>>,
    /// Make the sound without keeping it, for frames nobody will hear,
    /// like netplay's when it runs frames again after a rollback. It's
    /// still made, as the echo writes to the sound system's RAM.
    pub headless: bool,
}

fn clamp16(value: i32) -> i32 {
    value.clamp(-0x8000, 0x7FFF)
}

impl Default for Dsp {
    fn default() -> Dsp {
        let mut registers = [0; 128];
        // reset keys all voices off, mutes, and turns off echo writes
        registers[FLG] = 0xE0;
        Dsp {
            registers,
            voices: [Voice::default(); 8],
            counter: 0,
            noise: 0x4000,
            every_other_sample: true,
            new_kon: 0,
            kon: 0,
            koff: 0,
            echo_offset: 0,
            echo_length: 0,
            echo_history: [[0; 2]; 8],
            echo_position: 0,
            output: Output(Vec::with_capacity(2048)),
            headless: false,
        }
    }
}

impl Dsp {
    pub fn read(&self, address: u8) -> u8 {
        self.registers[(address & 0x7F) as usize]
    }

    pub fn write(&mut self, address: u8, value: u8) {
        let address = address as usize;
        // $80-$FF are read-only mirrors
        if address >= 0x80 {
            return;
        }
        match address {
            KON => self.new_kon = value,
            // writing ENDX clears it
            ENDX => {
                self.registers[ENDX] = 0;
                return;
            }
            _ => {}
        }
        self.registers[address] = value;
    }

    fn register(&self, voice: usize, register: usize) -> u8 {
        self.registers[voice * 0x10 + register]
    }

    /// Whether the counter steps an envelope or the noise at a rate this
    /// sample.
    fn steps(&self, rate: usize) -> bool {
        (self.counter + RATE_OFFSETS[rate]) % RATES[rate] == 0
    }

    /// The address of a sample's start, or for loop, where it loops back
    /// to, from the sample directory.
    fn sample_address(&self, ram: &[u8; 0x10000], voice: usize, lp: bool) -> u16 {
        let entry = (self.registers[DIR] as usize) * 0x100
            + (self.register(voice, SRCN) as usize) * 4
            + if lp { 2 } else { 0 };
        ram[entry & 0xFFFF] as u16 | (ram[(entry + 1) & 0xFFFF] as u16) << 8
    }

    /// Makes the next sample, reading samples from and writing the echo to
    /// the sound RAM.
    pub fn run_sample(&mut self, ram: &mut [u8; 0x10000]) {
        // KON and KOFF are read every other sample
        self.every_other_sample = !self.every_other_sample;
        if self.every_other_sample {
            self.new_kon &= !self.kon;
            self.kon = self.new_kon;
            self.koff = self.registers[KOFF];
        }

        self.counter -= 1;
        if self.counter < 0 {
            self.counter = COUNTER_RANGE - 1;
        }

        // the noise is a 15-bit shift register, shared by all voices
        if self.steps((self.registers[FLG] & 0x1F) as usize) {
            let feedback = (self.noise << 13) ^ (self.noise << 14);
            self.noise = (feedback & 0x4000) ^ (self.noise >> 1);
        }

        let mut main = [0i32; 2];
        let mut echo = [0i32; 2];
        let mut previous_output = 0;
        for voice in 0..8 {
            let output = self.run_voice(ram, voice, previous_output);
            previous_output = output;
            for (side, register) in [VOLL, VOLR].into_iter().enumerate() {
                let volume = self.register(voice, register) as i8 as i32;
                let amount = (output * volume) >> 7;
                main[side] = clamp16(main[side] + amount);
                if self.registers[EON] & (1 << voice) != 0 {
                    echo[side] = clamp16(echo[side] + amount);
                }
            }
        }

        let echo_out = self.run_echo(ram, echo);

        for (side, (master, echo_volume)) in
            [(MVOLL, EVOLL), (MVOLR, EVOLR)].into_iter().enumerate()
        {
            let mut sample = clamp16((main[side] * self.registers[master] as i8 as i32) >> 7);
            sample = clamp16(
                sample + ((echo_out[side] * self.registers[echo_volume] as i8 as i32) >> 7),
            );
            if self.registers[FLG] & 0x40 != 0 {
                sample = 0;
            }
            if !self.headless {
                self.output.push(sample as i16);
            }
        }
    }

    /// Runs a voice for a sample, returning its output, before its volume.
    /// pitch_input is the previous voice's output, for pitch modulation.
    fn run_voice(&mut self, ram: &mut [u8; 0x10000], i: usize, pitch_input: i32) -> i32 {
        let bit = 1u8 << i;
        let mut v = self.voices[i];
        let mut brr_header = ram[v.brr_address as usize];

        let mut pitch =
            (self.register(i, PITCHL) as i32 | (self.register(i, PITCHH) as i32) << 8) & 0x3FFF;
        if i > 0 && self.registers[PMON] & bit != 0 {
            pitch += ((pitch_input >> 5) * pitch) >> 10;
        }

        // a newly keyed on voice waits 5 samples, decoding its first 12
        // samples in the last 3
        if v.kon_delay > 0 {
            v.kon_delay -= 1;
            if v.kon_delay == 4 {
                v.brr_address = self.sample_address(ram, i, false);
                v.brr_offset = 1;
                v.buffer_position = 0;
                brr_header = 0;
            }
            v.envelope = 0;
            v.hidden_envelope = 0;
            v.position = if v.kon_delay & 3 != 0 { 0x4000 } else { 0 };
            pitch = 0;
        }

        // the voice's output: its samples interpolated, or noise, at the
        // envelope's level
        let mut output = 0;
        if v.envelope != 0 {
            output = if self.registers[NON] & bit != 0 {
                (self.noise * 2) as i16 as i32
            } else {
                interpolate(&v)
            };
            output = ((output * v.envelope) >> 11) & !1;
        }
        self.registers[i * 0x10 + ENVX] = (v.envelope >> 4) as u8;
        self.registers[i * 0x10 + OUTX] = (output >> 8) as u8;

        // soft reset, or a block that ends the sample, stops the voice
        if self.registers[FLG] & 0x80 != 0 || brr_header & 3 == 1 {
            v.mode = Envelope::Release;
            v.envelope = 0;
        }
        if self.every_other_sample {
            if self.koff & bit != 0 {
                v.mode = Envelope::Release;
            }
            if self.kon & bit != 0 {
                v.kon_delay = 5;
                v.mode = Envelope::Attack;
                self.registers[ENDX] &= !bit;
            }
        }

        if v.kon_delay == 0 {
            self.run_envelope(&mut v, i);
            if v.mode == Envelope::Release && v.envelope == 0 {
                // a silent voice stops decoding
                self.voices[i] = v;
                return output;
            }
        }

        // move through the samples, decoding the next 4 when needed
        let old_position = v.position;
        v.position = ((old_position & 0x3FFF) + pitch).min(0x7FFF);
        if old_position >= 0x4000 {
            self.decode_brr(ram, &mut v, i, brr_header);
        }
        self.voices[i] = v;
        output
    }

    /// Runs a voice's envelope for a sample.
    fn run_envelope(&self, v: &mut Voice, i: usize) {
        let mut envelope = v.envelope;
        if v.mode == Envelope::Release {
            v.envelope = (envelope - 8).max(0);
            return;
        }

        let adsr1 = self.register(i, ADSR1) as i32;
        let mut settings = self.register(i, ADSR2) as i32;
        let rate;
        if adsr1 & 0x80 != 0 {
            match v.mode {
                Envelope::Attack => {
                    rate = (adsr1 & 0x0F) * 2 + 1;
                    envelope += if rate < 31 { 0x20 } else { 0x400 };
                }
                Envelope::Decay => {
                    envelope -= 1;
                    envelope -= envelope >> 8;
                    rate = (adsr1 >> 3 & 0x0E) + 0x10;
                }
                _ => {
                    // sustain decreases exponentially
                    envelope -= 1;
                    envelope -= envelope >> 8;
                    v.hidden_envelope = envelope;
                    if self.steps((settings & 0x1F) as usize) {
                        v.envelope = envelope;
                    }
                    return;
                }
            }
        } else {
            settings = self.register(i, GAIN) as i32;
            let mode = settings >> 5;
            if mode < 4 {
                // direct gain sets the level
                envelope = settings * 0x10;
                rate = 31;
            } else {
                rate = settings & 0x1F;
                match mode {
                    4 => envelope -= 0x20,
                    5 => {
                        envelope -= 1;
                        envelope -= envelope >> 8;
                    }
                    _ => {
                        envelope += 0x20;
                        // bent increase slows down near the top
                        if mode == 7 && v.hidden_envelope as u32 >= 0x600 {
                            envelope += 0x08 - 0x20;
                        }
                    }
                }
            }
        }

        // decay ends at the sustain level
        if envelope >> 8 == settings >> 5 && v.mode == Envelope::Decay {
            v.mode = Envelope::Sustain;
        }
        v.hidden_envelope = envelope;
        if !(0..=0x7FF).contains(&envelope) {
            envelope = if envelope < 0 { 0 } else { 0x7FF };
            if v.mode == Envelope::Attack {
                v.mode = Envelope::Decay;
            }
        }
        if self.steps(rate as usize) {
            v.envelope = envelope;
        }
    }

    /// Decodes the next 4 samples of a voice's BRR data.
    fn decode_brr(&mut self, ram: &[u8; 0x10000], v: &mut Voice, i: usize, header: u8) {
        let address = v.brr_address.wrapping_add(v.brr_offset);
        let mut nibbles =
            (ram[address as usize] as u16) << 8 | ram[address.wrapping_add(1) as usize] as u16;

        // the next block, or the loop, when this one's done
        v.brr_offset += 2;
        if v.brr_offset >= 9 {
            v.brr_address = v.brr_address.wrapping_add(9);
            if header & 1 != 0 {
                v.brr_address = self.sample_address(ram, i, true);
                if v.kon_delay == 0 {
                    self.registers[ENDX] |= 1 << i;
                }
            }
            v.brr_offset = 1;
        }

        let shift = header >> 4;
        let filter = (header >> 2) & 3;
        for _ in 0..4 {
            let nibble = ((nibbles as i16) >> 12) as i32;
            nibbles <<= 4;
            let mut sample = if shift <= 12 {
                (nibble << shift) >> 1
            } else {
                (nibble >> 3) << 11
            };

            // the filter predicts the sample from the last 2, which are kept
            // as 15-bit values
            let previous =
                |back: usize| v.buffer[(v.buffer_position + BUFFER_SIZE - back) % BUFFER_SIZE] >> 1;
            let (old, older) = (previous(1), previous(2));
            sample += match filter {
                0 => 0,
                1 => old + ((-old) >> 4),
                2 => old * 2 + ((-old * 3) >> 5) - older + (older >> 4),
                _ => old * 2 + ((-old * 13) >> 6) - older + ((older * 3) >> 4),
            };

            // clamped to 16 bits, then cut to 15, losing the sign of
            // values that don't fit
            v.buffer[v.buffer_position] = ((clamp16(sample) * 2) as i16) as i32;
            v.buffer_position = (v.buffer_position + 1) % BUFFER_SIZE;
        }
    }

    /// Runs the echo for a sample: reads the oldest sample in the echo
    /// buffer, filters it, and writes the voices with echo on, plus
    /// feedback, in its place. Returns the filtered echo.
    fn run_echo(&mut self, ram: &mut [u8; 0x10000], input: [i32; 2]) -> [i32; 2] {
        let address = (self.registers[ESA] as u16) << 8;
        let address = address.wrapping_add(self.echo_offset);
        if self.echo_offset == 0 {
            self.echo_length = (self.registers[EDL] as u16 & 0x0F) * 0x800;
        }
        self.echo_offset += 4;
        if self.echo_offset >= self.echo_length {
            self.echo_offset = 0;
        }

        self.echo_position = (self.echo_position + 1) % 8;
        for side in 0..2 {
            let at = address.wrapping_add(side as u16 * 2);
            let sample = ram[at as usize] as u16 | (ram[at.wrapping_add(1) as usize] as u16) << 8;
            self.echo_history[self.echo_position][side] = (sample as i16 as i32) >> 1;
        }

        let mut filtered = [0; 2];
        for (side, out) in filtered.iter_mut().enumerate() {
            // the 7 oldest without overflow handling, then the newest with
            let mut sum = 0i32;
            for tap in 0..7 {
                let sample = self.echo_history[(self.echo_position + 1 + tap) % 8][side];
                sum += (sample * self.registers[FIR + tap * 0x10] as i8 as i32) >> 6;
            }
            sum = sum as i16 as i32;
            sum += (self.echo_history[self.echo_position][side]
                * self.registers[FIR + 0x70] as i8 as i32)
                >> 6;
            *out = clamp16(sum) & !1;
        }

        if self.registers[FLG] & 0x20 == 0 {
            for side in 0..2 {
                let feedback = (filtered[side] * self.registers[EFB] as i8 as i32) >> 7;
                let sample = (clamp16(input[side] + feedback) & !1) as u16;
                let at = address.wrapping_add(side as u16 * 2);
                ram[at as usize] = sample as u8;
                ram[at.wrapping_add(1) as usize] = (sample >> 8) as u8;
            }
        }
        filtered
    }
}

/// Interpolates between a voice's 4 samples around its position, with the
/// Gaussian curve, as the hardware does, overflows included.
fn interpolate(v: &Voice) -> i32 {
    let i = ((v.position >> 4) & 0xFF) as usize;
    let first = v.buffer_position + ((v.position >> 12) as usize);
    let sample = |n: usize| v.buffer[(first + n) % BUFFER_SIZE];
    let mut out = (GAUSS[0xFF - i] * sample(0)) >> 11;
    out += (GAUSS[0x1FF - i] * sample(1)) >> 11;
    out += (GAUSS[0x100 + i] * sample(2)) >> 11;
    out = out as i16 as i32;
    out += (GAUSS[i] * sample(3)) >> 11;
    clamp16(out) & !1
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn gauss_weights_add_up() {
        // each set of 4 weights should add to $800, and the real table's
        // are off by 1 at most
        for i in 0..256 {
            let sum = GAUSS[i] + GAUSS[0xFF - i] + GAUSS[0x100 + i] + GAUSS[0x1FF - i];
            assert!(
                (0x7FF..=0x801).contains(&sum),
                "weights {i} add up to {sum:#X}"
            );
        }
    }

    /// Writes a BRR sample into RAM at $1000, with a directory entry for
    /// it as sample 0, and sets up voice 0 to play it.
    fn setup(blocks: &[[u8; 9]]) -> (Dsp, Box<[u8; 0x10000]>) {
        let mut ram = Box::new([0u8; 0x10000]);
        for (i, block) in blocks.iter().enumerate() {
            ram[0x1000 + i * 9..0x1000 + i * 9 + 9].copy_from_slice(block);
        }
        // the directory at $0200: start and loop both at $1000
        ram[0x200..0x204].copy_from_slice(&[0x00, 0x10, 0x00, 0x10]);
        let mut dsp = Dsp::default();
        dsp.write(DIR as u8, 0x02);
        dsp.write(FLG as u8, 0x20); // unmuted, echo writes off
        dsp.write(MVOLL as u8, 0x7F);
        dsp.write(MVOLR as u8, 0x7F);
        dsp.write(VOLL as u8, 0x7F);
        dsp.write(VOLR as u8, 0x7F);
        dsp.write(PITCHH as u8, 0x10); // 32kHz, a sample per sample
        dsp.write(GAIN as u8, 0x7F); // full volume, directly
        (dsp, ram)
    }

    #[test]
    fn brr_decoding() {
        // shift 12, filter 0, looping: 7 then -7 alternating, twice per
        // nibble pair
        let block = [0xC3, 0x79, 0x79, 0x79, 0x79, 0x79, 0x79, 0x79, 0x79];
        let (mut dsp, mut ram) = setup(&[block]);
        let mut v = Voice {
            brr_address: 0x1000,
            brr_offset: 1,
            ..Voice::default()
        };
        dsp.decode_brr(&ram, &mut v, 0, block[0]);
        // 7 << 12 >> 1, and -7 << 12 >> 1, doubled
        assert_eq!(&v.buffer[..4], &[0x7000, -0x7000, 0x7000, -0x7000]);

        // keying it on, it plays, and loops back to its start
        dsp.write(KON as u8, 0x01);
        for _ in 0..64 {
            dsp.run_sample(&mut ram);
        }
        assert_ne!(
            dsp.output.iter().filter(|&&s| s != 0).count(),
            0,
            "the voice should be heard"
        );
        assert_eq!(dsp.registers[ENDX] & 1, 1, "the sample should have looped");
    }

    #[test]
    fn brr_filters() {
        // filter 1 from a starting sample of 0x800 (15-bit 0x400): the
        // filter adds old - old/16
        let mut v = Voice::default();
        v.buffer[BUFFER_SIZE - 1] = 0x800;
        let dsp = Dsp::default();
        let mut ram = Box::new([0u8; 0x10000]);
        ram[1] = 0x00;
        ram[2] = 0x00;
        let mut dsp = dsp;
        dsp.decode_brr(&ram, &mut v, 0, 0x04);
        // 0x400 + (-0x400 >> 4) = 0x3C0, then 0x3C0 - 0x3C = 0x384, ...
        assert_eq!(v.buffer[0] >> 1, 0x3C0);
        assert_eq!(v.buffer[1] >> 1, 0x3C0 + ((-0x3C0) >> 4));
    }

    /// Counts how often the left output goes from negative to positive.
    fn rising_crossings(output: &[i16]) -> usize {
        let left: Vec<i16> = output.iter().step_by(2).copied().collect();
        left.windows(2).filter(|w| w[0] < 0 && w[1] >= 0).count()
    }

    #[test]
    fn pitch() {
        // a square wave 16 samples long: 8 high, then 8 low, looping
        let block = [0xC3, 0x77, 0x77, 0x77, 0x77, 0x99, 0x99, 0x99, 0x99];
        for (pitch, hz) in [(0x1000u16, 2000), (0x0800, 1000), (0x2000, 4000)] {
            let (mut dsp, mut ram) = setup(&[block]);
            dsp.write(PITCHL as u8, pitch as u8);
            dsp.write(PITCHH as u8, (pitch >> 8) as u8);
            dsp.write(KON as u8, 0x01);
            // a second, after it starts
            for _ in 0..320 {
                dsp.run_sample(&mut ram);
            }
            dsp.output.clear();
            for _ in 0..32000 {
                dsp.run_sample(&mut ram);
            }
            let cycles = rising_crossings(&dsp.output);
            assert!(
                cycles.abs_diff(hz) <= 2,
                "pitch {pitch:#X} played at {cycles}Hz, not {hz}Hz"
            );
        }
    }

    #[test]
    fn attack_reaches_the_top() {
        // the fastest attack adds $400 a sample, then turns to decay
        let (mut dsp, _ram) = setup(&[[0; 9]]);
        dsp.write(ADSR1 as u8, 0x8F);
        let mut v = Voice {
            mode: Envelope::Attack,
            ..Voice::default()
        };
        dsp.run_envelope(&mut v, 0);
        assert_eq!(v.envelope, 0x400);
        dsp.run_envelope(&mut v, 0);
        assert_eq!(v.envelope, 0x7FF);
        assert_eq!(v.mode, Envelope::Decay);
    }

    #[test]
    fn release_fades_out() {
        let dsp = Dsp::default();
        let mut v = Voice {
            mode: Envelope::Release,
            envelope: 0x20,
            ..Voice::default()
        };
        for expected in [0x18, 0x10, 0x08, 0x00, 0x00] {
            dsp.run_envelope(&mut v, 0);
            assert_eq!(v.envelope, expected);
        }
    }
}
