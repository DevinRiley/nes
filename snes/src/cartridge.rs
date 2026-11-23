//! SNES cartridges come in two common layouts, which decide where the ROM
//! appears in the CPU's address space:
//!
//!   - LoROM: 32KB of ROM in the upper half of each bank, $8000-$FFFF, with
//!     save RAM in banks $70-$7D
//!   - HiROM: 64KB of ROM in each of banks $40-$7D and $C0-$FF, also
//!     visible in the upper halves of banks $00-$3F and $80-$BF, with save
//!     RAM at $6000-$7FFF in banks $20-$3F
//!
//! ROM files don't say which they use. Each layout puts a header at the
//! end of the first 32KB or 64KB, and the one that looks most like a real
//! header is chosen.
//!
//! See: https://snes.nesdev.org/wiki/ROM_header and
//! https://snes.nesdev.org/wiki/Memory_map

use std::sync::Arc;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Mapping {
    LoRom,
    HiRom,
}

#[derive(Clone)]
pub struct Cartridge {
    pub title: String,
    pub mapping: Mapping,
    /// Shared, as saved states don't need copies of it
    rom: Arc<[u8]>,
    /// Battery-backed save RAM, if the cartridge has any
    pub sram: Vec<u8>,
}

impl Cartridge {
    pub fn new(data: &[u8]) -> Result<Cartridge, String> {
        // some copiers added a 512 byte header of their own
        let rom = if data.len() % 1024 == 512 {
            &data[512..]
        } else {
            data
        };
        if rom.len() < 0x8000 {
            return Err(format!(
                "a {} byte ROM is too small to be an SNES game",
                rom.len()
            ));
        }

        let lo = score_header(rom, 0x7FC0, Mapping::LoRom);
        let hi = score_header(rom, 0xFFC0, Mapping::HiRom);
        let (mapping, header) = if hi > lo {
            (Mapping::HiRom, 0xFFC0)
        } else {
            (Mapping::LoRom, 0x7FC0)
        };

        let title = rom[header..header + 21]
            .iter()
            .map(|&c| {
                if c.is_ascii_graphic() || c == b' ' {
                    c as char
                } else {
                    '?'
                }
            })
            .collect::<String>();
        let sram_size = match rom[header + 0x18] {
            0 => 0,
            size @ 1..=8 => 1024 << size,
            _ => 0,
        };

        Ok(Cartridge {
            title: title.trim_end().to_string(),
            mapping,
            rom: rom.into(),
            sram: vec![0; sram_size],
        })
    }

    /// Reads from the cartridge, if it has something at the address.
    pub fn read(&self, address: u32) -> Option<u8> {
        if let Some(offset) = self.sram_offset(address) {
            return Some(self.sram[offset]);
        }
        self.rom_offset(address).map(|offset| self.rom[offset])
    }

    pub fn write(&mut self, address: u32, value: u8) {
        if let Some(offset) = self.sram_offset(address) {
            self.sram[offset] = value;
        }
    }

    fn rom_offset(&self, address: u32) -> Option<usize> {
        let bank = (address >> 16) as usize;
        let offset = (address & 0xFFFF) as usize;
        let offset = match self.mapping {
            Mapping::LoRom => {
                // banks $40-$7D and $C0-$FF mirror the upper halves in
                // their lower halves
                if offset < 0x8000 && bank & 0x40 == 0 {
                    return None;
                }
                (bank & 0x7F) * 0x8000 + (offset & 0x7FFF)
            }
            Mapping::HiRom => {
                if offset < 0x8000 && bank & 0x40 == 0 {
                    return None;
                }
                (bank & 0x3F) * 0x10000 + offset
            }
        };
        Some(mirror(offset, self.rom.len()))
    }

    fn sram_offset(&self, address: u32) -> Option<usize> {
        if self.sram.is_empty() {
            return None;
        }
        let bank = (address >> 16) as usize;
        let offset = (address & 0xFFFF) as usize;
        let offset = match self.mapping {
            Mapping::LoRom if (0x70..=0x7D).contains(&(bank & 0x7F)) && offset < 0x8000 => {
                (bank & 0x0F) * 0x8000 + offset
            }
            Mapping::HiRom
                if (0x20..=0x3F).contains(&(bank & 0x7F)) && (0x6000..0x8000).contains(&offset) =>
            {
                (bank & 0x1F) * 0x2000 + offset - 0x6000
            }
            _ => return None,
        };
        Some(offset % self.sram.len())
    }
}

/// Maps an offset into a ROM whose size might not be a power of 2. Such
/// ROMs are made of a power of 2 sized part and a smaller one after it,
/// which repeats to fill the space a power of 2 sized ROM would take.
fn mirror(offset: usize, size: usize) -> usize {
    let mut offset = offset;
    let mut base = 0;
    let mut size = size;
    let mut mask = size.next_power_of_two();
    while offset >= size {
        offset &= mask - 1;
        if offset < size {
            break;
        }
        // the part after the largest power of 2 below the size repeats
        let part = mask >> 1;
        if offset >= part && size > part {
            offset -= part;
            base += part;
            size -= part;
            mask = size.next_power_of_two();
        } else {
            mask = part;
        }
    }
    base + offset
}

/// How much the bytes at a header's location look like a real header.
fn score_header(rom: &[u8], header: usize, mapping: Mapping) -> i32 {
    if rom.len() < header + 0x40 {
        return i32::MIN;
    }
    let byte = |offset: usize| rom[header + offset];
    let word = |offset: usize| byte(offset) as u16 | (byte(offset + 1) as u16) << 8;
    let mut score = 0;

    // the checksum and its complement add up to $FFFF
    if word(0x1C).wrapping_add(word(0x1E)) == 0xFFFF {
        score += 4;
    }
    // the map mode byte says which layout
    let map_mode = byte(0x15) & 0xEF; // without the fast ROM bit
    match (mapping, map_mode) {
        (Mapping::LoRom, 0x20) | (Mapping::HiRom, 0x21) => score += 2,
        (Mapping::HiRom, 0x25) => score += 1, // ExHiROM, mapped like HiROM for now
        _ => {}
    }
    // the reset vector points at ROM, and a game's first instruction is
    // often to disable interrupts or clear the decimal flag
    let reset = word(0x3C) as usize;
    if reset >= 0x8000 {
        score += 1;
        let first = match mapping {
            Mapping::LoRom => reset - 0x8000,
            Mapping::HiRom => reset,
        };
        if let Some(&opcode) = rom.get(first)
            && matches!(
                opcode,
                0x78 | 0x18 | 0x38 | 0x9C | 0x4C | 0x5C | 0xC2 | 0xE2
            )
        {
            score += 2;
        }
    } else {
        score -= 4;
    }
    // the title is printable
    if (0..21).all(|i| byte(i) == 0 || (0x20..0x7F).contains(&byte(i))) {
        score += 1;
    }
    score
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn mirroring() {
        // a power of 2 just repeats
        assert_eq!(mirror(0x1234, 0x1000), 0x234);
        // 3MB is 2MB, then 1MB repeated
        assert_eq!(mirror(0x10_0000, 0x30_0000), 0x10_0000);
        assert_eq!(mirror(0x30_0000, 0x30_0000), 0x20_0000);
        assert_eq!(mirror(0x38_0000, 0x30_0000), 0x28_0000);
    }
}
