//! The SPC700 is the CPU of the SNES's sound system: an 8-bit CPU at about
//! 1.024MHz, with its own 64KB of RAM, which it shares with the DSP that
//! mixes the sound. The main CPU can only reach it through 4 ports, and
//! uploads its code and music through them, with the help of a small boot
//! ROM.
//!
//! Like the 65816, every cycle is one call to its bus, so its timers and
//! the DSP can run in step with it.
//!
//! See: https://snes.nesdev.org/wiki/SPC-700_instruction_set and
//! https://problemkaputt.de/fullsnes.htm#snesapuspc700cpuoverview

/// What the SPC700 reads and writes through, a cycle at a time.
pub trait Bus {
    fn read(&mut self, address: u16) -> u8;
    fn write(&mut self, address: u16, value: u8);

    /// A cycle the SPC700 spends on its own, without using the bus
    fn idle(&mut self);
}

// The status register's flags
pub const CARRY: u8 = 0x01;
pub const ZERO: u8 = 0x02;
pub const INTERRUPT: u8 = 0x04;
pub const HALF_CARRY: u8 = 0x08;
pub const BREAK: u8 = 0x10;
/// Direct page addresses are in page 1, rather than 0
pub const DIRECT_PAGE: u8 = 0x20;
pub const OVERFLOW: u8 = 0x40;
pub const NEGATIVE: u8 = 0x80;

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub struct Spc700 {
    pub a: u8,
    pub x: u8,
    pub y: u8,
    /// The stack pointer, which is in page 1
    pub sp: u8,
    pub pc: u16,
    /// The status register: NVPBHIZC
    pub psw: u8,
    /// SLEEP or STOP was run, which stop the SPC700 until it's reset, as
    /// nothing on the SNES interrupts it
    pub stopped: bool,
}

/// The arithmetic and logic operations, which instructions with many
/// addressing modes share.
#[derive(Clone, Copy)]
enum Alu {
    Or,
    And,
    Eor,
    Cmp,
    Adc,
    Sbc,
    Mov,
}

/// The read-modify-write operations.
#[derive(Clone, Copy)]
enum Modify {
    Asl,
    Rol,
    Lsr,
    Ror,
    Inc,
    Dec,
}

impl Spc700 {
    fn flag(&mut self, flag: u8, on: bool) {
        if on {
            self.psw |= flag;
        } else {
            self.psw &= !flag;
        }
    }

    fn set_nz(&mut self, value: u8) {
        self.flag(ZERO, value == 0);
        self.flag(NEGATIVE, value & 0x80 != 0);
    }

    fn carry(&self) -> u8 {
        self.psw & CARRY
    }

    // The bus

    fn fetch<B: Bus>(&mut self, bus: &mut B) -> u8 {
        let value = bus.read(self.pc);
        self.pc = self.pc.wrapping_add(1);
        value
    }

    fn fetch_16<B: Bus>(&mut self, bus: &mut B) -> u16 {
        let low = self.fetch(bus) as u16;
        low | (self.fetch(bus) as u16) << 8
    }

    /// Reads the next byte without using it, as many instructions do on
    /// their second cycle.
    fn dummy_read<B: Bus>(&mut self, bus: &mut B) {
        bus.read(self.pc);
    }

    /// The address of a direct page byte, in page 0 or 1.
    fn direct(&self, offset: u8) -> u16 {
        (((self.psw & DIRECT_PAGE) as u16) << 3) | offset as u16
    }

    fn load<B: Bus>(&mut self, bus: &mut B, offset: u8) -> u8 {
        bus.read(self.direct(offset))
    }

    fn store<B: Bus>(&mut self, bus: &mut B, offset: u8, value: u8) {
        bus.write(self.direct(offset), value);
    }

    fn push<B: Bus>(&mut self, bus: &mut B, value: u8) {
        bus.write(0x0100 | self.sp as u16, value);
        self.sp = self.sp.wrapping_sub(1);
    }

    fn pull<B: Bus>(&mut self, bus: &mut B) -> u8 {
        self.sp = self.sp.wrapping_add(1);
        bus.read(0x0100 | self.sp as u16)
    }

    // Arithmetic

    fn add(&mut self, x: u8, y: u8) -> u8 {
        let result = x as u16 + y as u16 + self.carry() as u16;
        let r = result as u8;
        self.flag(CARRY, result > 0xFF);
        self.flag(HALF_CARRY, (x ^ y ^ r) & 0x10 != 0);
        self.flag(OVERFLOW, !(x ^ y) & (x ^ r) & 0x80 != 0);
        self.set_nz(r);
        r
    }

    fn compare(&mut self, x: u8, y: u8) {
        self.flag(CARRY, x >= y);
        self.set_nz(x.wrapping_sub(y));
    }

    /// Applies an operation to x and y, returning the new value of x.
    fn alu(&mut self, operation: Alu, x: u8, y: u8) -> u8 {
        let result = match operation {
            Alu::Or => x | y,
            Alu::And => x & y,
            Alu::Eor => x ^ y,
            Alu::Cmp => {
                self.compare(x, y);
                return x;
            }
            Alu::Adc => return self.add(x, y),
            Alu::Sbc => return self.add(x, !y),
            Alu::Mov => y,
        };
        self.set_nz(result);
        result
    }

    fn modify_value(&mut self, operation: Modify, value: u8) -> u8 {
        let result = match operation {
            Modify::Asl => {
                self.flag(CARRY, value & 0x80 != 0);
                value << 1
            }
            Modify::Rol => {
                let carry = self.carry();
                self.flag(CARRY, value & 0x80 != 0);
                value << 1 | carry
            }
            Modify::Lsr => {
                self.flag(CARRY, value & 1 != 0);
                value >> 1
            }
            Modify::Ror => {
                let carry = self.carry();
                self.flag(CARRY, value & 1 != 0);
                value >> 1 | carry << 7
            }
            Modify::Inc => value.wrapping_add(1),
            Modify::Dec => value.wrapping_sub(1),
        };
        self.set_nz(result);
        result
    }

    fn ya(&self) -> u16 {
        (self.y as u16) << 8 | self.a as u16
    }

    fn set_ya(&mut self, value: u16) {
        self.a = value as u8;
        self.y = (value >> 8) as u8;
    }

    // Addressing modes, and the instructions that use many of them

    /// Applies an operation to the accumulator, or for a store, writes it.
    fn accumulator_op(&mut self, operation: Alu, value: u8) {
        self.a = self.alu(operation, self.a, value);
    }

    /// Reads the operand of the instructions arranged in a regular pattern
    /// in the opcodes OR, AND, EOR, CMP, ADC, SBC, and MOV A: each takes 8
    /// addressing modes, chosen by the opcode's low bits, with the
    /// accumulator.
    fn group_1_operand<B: Bus>(&mut self, bus: &mut B, opcode: u8) -> u8 {
        match opcode & 0x1F {
            0x04 => {
                let address = self.fetch(bus);
                self.load(bus, address)
            }
            0x05 => {
                let address = self.fetch_16(bus);
                bus.read(address)
            }
            0x06 => {
                self.dummy_read(bus);
                self.load(bus, self.x)
            }
            0x07 => {
                let pointer = self.fetch(bus).wrapping_add(self.x);
                bus.idle();
                let address = self.read_pointer(bus, pointer);
                bus.read(address)
            }
            0x08 => self.fetch(bus),
            0x14 => {
                let address = self.fetch(bus);
                bus.idle();
                self.load(bus, address.wrapping_add(self.x))
            }
            0x15 | 0x16 => {
                let address = self.fetch_16(bus);
                bus.idle();
                let index = if opcode & 0x1F == 0x15 {
                    self.x
                } else {
                    self.y
                };
                bus.read(address.wrapping_add(index as u16))
            }
            0x17 => {
                let pointer = self.fetch(bus);
                bus.idle();
                let address = self.read_pointer(bus, pointer);
                bus.read(address.wrapping_add(self.y as u16))
            }
            _ => unreachable!(),
        }
    }

    /// Reads a 16-bit pointer from the direct page.
    fn read_pointer<B: Bus>(&mut self, bus: &mut B, offset: u8) -> u16 {
        let low = self.load(bus, offset) as u16;
        low | (self.load(bus, offset.wrapping_add(1)) as u16) << 8
    }

    /// Runs one of OR, AND, EOR, CMP, ADC, or SBC on 2 bytes of memory,
    /// with the opcodes ending in 9 (direct page to direct page), 8
    /// (immediate to direct page), or 9 with bit 4 set ((X) with (Y)).
    fn memory_op<B: Bus>(&mut self, bus: &mut B, opcode: u8, operation: Alu) {
        let (value, target) = match opcode & 0x1F {
            0x09 => {
                let source = self.fetch(bus);
                let value = self.load(bus, source);
                (value, self.fetch(bus))
            }
            0x18 => {
                let value = self.fetch(bus);
                (value, self.fetch(bus))
            }
            _ => {
                self.dummy_read(bus);
                let value = self.load(bus, self.y);
                (value, self.x)
            }
        };
        let current = self.load(bus, target);
        let result = self.alu(operation, current, value);
        if let Alu::Cmp = operation {
            bus.idle();
        } else {
            self.store(bus, target, result);
        }
    }

    fn modify_direct<B: Bus>(&mut self, bus: &mut B, operation: Modify, indexed: bool) {
        let mut address = self.fetch(bus);
        if indexed {
            bus.idle();
            address = address.wrapping_add(self.x);
        }
        let value = self.load(bus, address);
        let result = self.modify_value(operation, value);
        self.store(bus, address, result);
    }

    fn modify_absolute<B: Bus>(&mut self, bus: &mut B, operation: Modify) {
        let address = self.fetch_16(bus);
        let value = bus.read(address);
        let result = self.modify_value(operation, value);
        bus.write(address, result);
    }

    fn modify_register<B: Bus>(&mut self, bus: &mut B, operation: Modify, value: u8) -> u8 {
        self.dummy_read(bus);
        self.modify_value(operation, value)
    }

    fn branch<B: Bus>(&mut self, bus: &mut B, taken: bool) {
        let offset = self.fetch(bus) as i8;
        if taken {
            bus.idle();
            bus.idle();
            self.pc = self.pc.wrapping_add(offset as u16);
        }
    }

    fn call<B: Bus>(&mut self, bus: &mut B, address: u16) {
        self.push(bus, (self.pc >> 8) as u8);
        self.push(bus, self.pc as u8);
        self.pc = address;
    }

    /// Reads the byte and bit number of the bit instructions, which pack
    /// a 13-bit address and 3-bit bit number into 2 bytes.
    fn fetch_bit_address<B: Bus>(&mut self, bus: &mut B) -> (u16, u8) {
        let operand = self.fetch_16(bus);
        (operand & 0x1FFF, (operand >> 13) as u8)
    }

    /// Writes a value to a register, from the A, X, or Y, setting N and Z.
    fn transfer<B: Bus>(&mut self, bus: &mut B, value: u8) -> u8 {
        self.dummy_read(bus);
        self.set_nz(value);
        value
    }

    /// Runs the next instruction.
    pub fn step<B: Bus>(&mut self, bus: &mut B) {
        if self.stopped {
            self.dummy_read(bus);
            bus.idle();
            return;
        }

        let opcode = self.fetch(bus);
        let low = opcode & 0x1F;
        // OR, AND, EOR, CMP, ADC, SBC, and MOV A take the same 8 addressing
        // modes, in the same places. The row between, $C0-$DF, has the
        // stores.
        if matches!(low, 0x04..=0x08 | 0x14..=0x17) {
            let operation = match opcode >> 5 {
                0 => Alu::Or,
                1 => Alu::And,
                2 => Alu::Eor,
                3 => Alu::Cmp,
                4 => Alu::Adc,
                5 => Alu::Sbc,
                7 => Alu::Mov,
                _ => return self.step_other(bus, opcode),
            };
            let value = self.group_1_operand(bus, opcode);
            self.accumulator_op(operation, value);
            return;
        }
        if matches!(low, 0x09 | 0x18 | 0x19) && opcode >> 5 <= 5 {
            let operation =
                [Alu::Or, Alu::And, Alu::Eor, Alu::Cmp, Alu::Adc, Alu::Sbc][(opcode >> 5) as usize];
            self.memory_op(bus, opcode, operation);
            return;
        }
        self.step_other(bus, opcode);
    }

    fn step_other<B: Bus>(&mut self, bus: &mut B, opcode: u8) {
        match opcode {
            0x00 => self.dummy_read(bus),

            // TCALL calls an address from a table at the top of memory
            0x01 | 0x11 | 0x21 | 0x31 | 0x41 | 0x51 | 0x61 | 0x71 | 0x81 | 0x91 | 0xA1 | 0xB1
            | 0xC1 | 0xD1 | 0xE1 | 0xF1 => {
                self.dummy_read(bus);
                bus.idle();
                let vector = 0xFFDE - ((opcode >> 4) as u16) * 2;
                self.push(bus, (self.pc >> 8) as u8);
                self.push(bus, self.pc as u8);
                bus.idle();
                let low = bus.read(vector) as u16;
                self.pc = low | (bus.read(vector + 1) as u16) << 8;
            }

            // SET1 and CLR1 set and clear a bit of a direct page byte
            _ if opcode & 0x0F == 0x02 => {
                let address = self.fetch(bus);
                let value = self.load(bus, address);
                let bit = 1 << (opcode >> 5);
                let value = if opcode & 0x10 == 0 {
                    value | bit
                } else {
                    value & !bit
                };
                self.store(bus, address, value);
            }

            // BBS and BBC branch on a bit of a direct page byte
            _ if opcode & 0x0F == 0x03 => {
                let address = self.fetch(bus);
                let value = self.load(bus, address);
                bus.idle();
                let offset = self.fetch(bus) as i8;
                let set = value & (1 << (opcode >> 5)) != 0;
                if set == (opcode & 0x10 == 0) {
                    bus.idle();
                    bus.idle();
                    self.pc = self.pc.wrapping_add(offset as u16);
                }
            }

            // Bit operations on the carry and a bit of memory
            0x0A | 0x2A | 0x4A | 0x6A | 0x8A | 0xAA => {
                let (address, bit) = self.fetch_bit_address(bus);
                let set = bus.read(address) >> bit & 1 != 0;
                let carry = self.psw & CARRY != 0;
                let result = match opcode {
                    0x0A => {
                        bus.idle();
                        carry || set
                    }
                    0x2A => {
                        bus.idle();
                        carry || !set
                    }
                    0x4A => carry && set,
                    0x6A => carry && !set,
                    0x8A => {
                        bus.idle();
                        carry != set
                    }
                    _ => set,
                };
                self.flag(CARRY, result);
            }
            0xCA => {
                let (address, bit) = self.fetch_bit_address(bus);
                let value = bus.read(address);
                bus.idle();
                let value = (value & !(1 << bit)) | self.carry() << bit;
                bus.write(address, value);
            }
            0xEA => {
                let (address, bit) = self.fetch_bit_address(bus);
                let value = bus.read(address) ^ (1 << bit);
                bus.write(address, value);
            }

            // Shifts, rotates, increments, and decrements
            0x0B => self.modify_direct(bus, Modify::Asl, false),
            0x0C => self.modify_absolute(bus, Modify::Asl),
            0x1B => self.modify_direct(bus, Modify::Asl, true),
            0x1C => self.a = self.modify_register(bus, Modify::Asl, self.a),
            0x2B => self.modify_direct(bus, Modify::Rol, false),
            0x2C => self.modify_absolute(bus, Modify::Rol),
            0x3B => self.modify_direct(bus, Modify::Rol, true),
            0x3C => self.a = self.modify_register(bus, Modify::Rol, self.a),
            0x4B => self.modify_direct(bus, Modify::Lsr, false),
            0x4C => self.modify_absolute(bus, Modify::Lsr),
            0x5B => self.modify_direct(bus, Modify::Lsr, true),
            0x5C => self.a = self.modify_register(bus, Modify::Lsr, self.a),
            0x6B => self.modify_direct(bus, Modify::Ror, false),
            0x6C => self.modify_absolute(bus, Modify::Ror),
            0x7B => self.modify_direct(bus, Modify::Ror, true),
            0x7C => self.a = self.modify_register(bus, Modify::Ror, self.a),
            0x8B => self.modify_direct(bus, Modify::Dec, false),
            0x8C => self.modify_absolute(bus, Modify::Dec),
            0x9B => self.modify_direct(bus, Modify::Dec, true),
            0x9C => self.a = self.modify_register(bus, Modify::Dec, self.a),
            0xAB => self.modify_direct(bus, Modify::Inc, false),
            0xAC => self.modify_absolute(bus, Modify::Inc),
            0xBB => self.modify_direct(bus, Modify::Inc, true),
            0xBC => self.a = self.modify_register(bus, Modify::Inc, self.a),
            0x1D => self.x = self.modify_register(bus, Modify::Dec, self.x),
            0x3D => self.x = self.modify_register(bus, Modify::Inc, self.x),
            0xDC => self.y = self.modify_register(bus, Modify::Dec, self.y),
            0xFC => self.y = self.modify_register(bus, Modify::Inc, self.y),

            // 16-bit operations on YA, and the direct page
            0x1A | 0x3A => {
                let address = self.fetch(bus);
                let low = self.load(bus, address);
                let adjust: u16 = if opcode == 0x3A { 1 } else { 0xFFFF };
                let result = (low as u16).wrapping_add(adjust);
                self.store(bus, address, result as u8);
                let high = self.load(bus, address.wrapping_add(1));
                let result = result.wrapping_add((high as u16) << 8);
                self.store(bus, address.wrapping_add(1), (result >> 8) as u8);
                self.flag(ZERO, result == 0);
                self.flag(NEGATIVE, result & 0x8000 != 0);
            }
            0x5A | 0x7A | 0x9A | 0xBA => {
                let address = self.fetch(bus);
                let low = self.load(bus, address) as u16;
                if opcode != 0x5A {
                    bus.idle();
                }
                let value = low | (self.load(bus, address.wrapping_add(1)) as u16) << 8;
                let ya = self.ya();
                match opcode {
                    0x5A => {
                        self.flag(CARRY, ya >= value);
                        let result = ya.wrapping_sub(value);
                        self.flag(ZERO, result == 0);
                        self.flag(NEGATIVE, result & 0x8000 != 0);
                    }
                    0x7A | 0x9A => {
                        // the low bytes, then the high bytes, carrying
                        let subtract = opcode == 0x9A;
                        self.flag(CARRY, subtract);
                        let other = if subtract { !value } else { value };
                        let low = self.add(ya as u8, other as u8);
                        let high = self.add((ya >> 8) as u8, (other >> 8) as u8);
                        let result = (high as u16) << 8 | low as u16;
                        self.set_ya(result);
                        self.flag(ZERO, result == 0);
                    }
                    _ => {
                        self.set_ya(value);
                        self.flag(ZERO, value == 0);
                        self.flag(NEGATIVE, value & 0x8000 != 0);
                    }
                }
            }
            0xDA => {
                let address = self.fetch(bus);
                self.load(bus, address);
                self.store(bus, address, self.a);
                self.store(bus, address.wrapping_add(1), self.y);
            }

            // Compares with X and Y
            0x1E | 0x3E | 0xC8 | 0x5E | 0x7E | 0xAD => {
                let value = match opcode {
                    0x1E | 0x5E => {
                        let address = self.fetch_16(bus);
                        bus.read(address)
                    }
                    0x3E | 0x7E => {
                        let address = self.fetch(bus);
                        self.load(bus, address)
                    }
                    _ => self.fetch(bus),
                };
                let register = if matches!(opcode, 0x1E | 0x3E | 0xC8) {
                    self.x
                } else {
                    self.y
                };
                self.compare(register, value);
            }

            // Jumps, calls, and returns
            0x1F => {
                let address = self.fetch_16(bus).wrapping_add(self.x as u16);
                bus.idle();
                let low = bus.read(address) as u16;
                self.pc = low | (bus.read(address.wrapping_add(1)) as u16) << 8;
            }
            0x5F => self.pc = self.fetch_16(bus),
            0x3F => {
                let address = self.fetch_16(bus);
                bus.idle();
                self.call(bus, address);
                bus.idle();
                bus.idle();
            }
            0x4F => {
                let address = 0xFF00 | self.fetch(bus) as u16;
                bus.idle();
                self.call(bus, address);
                bus.idle();
            }
            0x6F => {
                self.dummy_read(bus);
                bus.idle();
                let low = self.pull(bus) as u16;
                self.pc = low | (self.pull(bus) as u16) << 8;
            }
            0x7F => {
                self.dummy_read(bus);
                bus.idle();
                self.psw = self.pull(bus);
                let low = self.pull(bus) as u16;
                self.pc = low | (self.pull(bus) as u16) << 8;
            }
            0x0F => {
                self.dummy_read(bus);
                self.push(bus, (self.pc >> 8) as u8);
                self.push(bus, self.pc as u8);
                self.push(bus, self.psw);
                bus.idle();
                let low = bus.read(0xFFDE) as u16;
                self.pc = low | (bus.read(0xFFDF) as u16) << 8;
                self.psw = (self.psw | BREAK) & !INTERRUPT;
            }

            // Branches
            0x10 => self.branch(bus, self.psw & NEGATIVE == 0),
            0x30 => self.branch(bus, self.psw & NEGATIVE != 0),
            0x50 => self.branch(bus, self.psw & OVERFLOW == 0),
            0x70 => self.branch(bus, self.psw & OVERFLOW != 0),
            0x90 => self.branch(bus, self.psw & CARRY == 0),
            0xB0 => self.branch(bus, self.psw & CARRY != 0),
            0xD0 => self.branch(bus, self.psw & ZERO == 0),
            0xF0 => self.branch(bus, self.psw & ZERO != 0),
            0x2F => self.branch(bus, true),
            0x2E | 0xDE => {
                // CBNE branches if a direct page byte isn't A
                let mut address = self.fetch(bus);
                if opcode == 0xDE {
                    bus.idle();
                    address = address.wrapping_add(self.x);
                }
                let value = self.load(bus, address);
                bus.idle();
                self.branch(bus, value != self.a);
            }
            0x6E => {
                // DBNZ decrements a direct page byte, and branches if it
                // isn't 0
                let address = self.fetch(bus);
                let value = self.load(bus, address).wrapping_sub(1);
                self.store(bus, address, value);
                self.branch(bus, value != 0);
            }
            0xFE => {
                self.dummy_read(bus);
                bus.idle();
                self.y = self.y.wrapping_sub(1);
                self.branch(bus, self.y != 0);
            }

            // Flags
            0x20 | 0x40 | 0x60 | 0x80 | 0xE0 | 0xED | 0xA0 | 0xC0 => {
                self.dummy_read(bus);
                match opcode {
                    0x20 => self.psw &= !DIRECT_PAGE,
                    0x40 => self.psw |= DIRECT_PAGE,
                    0x60 => self.psw &= !CARRY,
                    0x80 => self.psw |= CARRY,
                    0xE0 => self.psw &= !(OVERFLOW | HALF_CARRY),
                    0xED => {
                        bus.idle();
                        self.psw ^= CARRY;
                    }
                    0xA0 => {
                        bus.idle();
                        self.psw |= INTERRUPT;
                    }
                    _ => {
                        bus.idle();
                        self.psw &= !INTERRUPT;
                    }
                }
            }

            // The stack
            0x0D | 0x2D | 0x4D | 0x6D => {
                self.dummy_read(bus);
                let value = match opcode {
                    0x0D => self.psw,
                    0x2D => self.a,
                    0x4D => self.x,
                    _ => self.y,
                };
                self.push(bus, value);
                bus.idle();
            }
            0x8E | 0xAE | 0xCE | 0xEE => {
                self.dummy_read(bus);
                bus.idle();
                let value = self.pull(bus);
                match opcode {
                    0x8E => self.psw = value,
                    0xAE => self.a = value,
                    0xCE => self.x = value,
                    _ => self.y = value,
                }
            }

            // TSET1 and TCLR1 set and clear bits of memory, with A as a
            // mask, comparing A with the memory first
            0x0E | 0x4E => {
                let address = self.fetch_16(bus);
                let value = bus.read(address);
                self.set_nz(self.a.wrapping_sub(value));
                bus.read(address);
                let result = if opcode == 0x0E {
                    value | self.a
                } else {
                    value & !self.a
                };
                bus.write(address, result);
            }

            // Stores
            0xC4 | 0xD8 | 0xCB => {
                let address = self.fetch(bus);
                let value = match opcode {
                    0xC4 => self.a,
                    0xD8 => self.x,
                    _ => self.y,
                };
                self.load(bus, address);
                self.store(bus, address, value);
            }
            0xD4 | 0xDB | 0xD9 => {
                let address = self.fetch(bus);
                bus.idle();
                let (value, index) = match opcode {
                    0xD4 => (self.a, self.x),
                    0xDB => (self.y, self.x),
                    _ => (self.x, self.y),
                };
                let address = address.wrapping_add(index);
                self.load(bus, address);
                self.store(bus, address, value);
            }
            0xC5 | 0xC9 | 0xCC => {
                let address = self.fetch_16(bus);
                let value = match opcode {
                    0xC5 => self.a,
                    0xC9 => self.x,
                    _ => self.y,
                };
                bus.read(address);
                bus.write(address, value);
            }
            0xD5 | 0xD6 => {
                let address = self.fetch_16(bus);
                bus.idle();
                let index = if opcode == 0xD5 { self.x } else { self.y };
                let address = address.wrapping_add(index as u16);
                bus.read(address);
                bus.write(address, self.a);
            }
            0xC6 => {
                self.dummy_read(bus);
                self.load(bus, self.x);
                self.store(bus, self.x, self.a);
            }
            0xC7 => {
                let pointer = self.fetch(bus).wrapping_add(self.x);
                bus.idle();
                let address = self.read_pointer(bus, pointer);
                bus.read(address);
                bus.write(address, self.a);
            }
            0xD7 => {
                let pointer = self.fetch(bus);
                let address = self.read_pointer(bus, pointer);
                bus.idle();
                let address = address.wrapping_add(self.y as u16);
                bus.read(address);
                bus.write(address, self.a);
            }
            0xAF => {
                self.dummy_read(bus);
                bus.idle();
                self.store(bus, self.x, self.a);
                self.x = self.x.wrapping_add(1);
            }
            0x8F => {
                let value = self.fetch(bus);
                let address = self.fetch(bus);
                self.load(bus, address);
                self.store(bus, address, value);
            }
            0xFA => {
                let source = self.fetch(bus);
                let value = self.load(bus, source);
                let target = self.fetch(bus);
                self.store(bus, target, value);
            }

            // Loads into X and Y
            0xCD | 0xF8 | 0xF9 | 0xE9 => {
                let value = match opcode {
                    0xCD => self.fetch(bus),
                    0xF8 => {
                        let address = self.fetch(bus);
                        self.load(bus, address)
                    }
                    0xF9 => {
                        let address = self.fetch(bus);
                        bus.idle();
                        self.load(bus, address.wrapping_add(self.y))
                    }
                    _ => {
                        let address = self.fetch_16(bus);
                        bus.read(address)
                    }
                };
                self.x = value;
                self.set_nz(value);
            }
            0x8D | 0xEB | 0xFB | 0xEC => {
                let value = match opcode {
                    0x8D => self.fetch(bus),
                    0xEB => {
                        let address = self.fetch(bus);
                        self.load(bus, address)
                    }
                    0xFB => {
                        let address = self.fetch(bus);
                        bus.idle();
                        self.load(bus, address.wrapping_add(self.x))
                    }
                    _ => {
                        let address = self.fetch_16(bus);
                        bus.read(address)
                    }
                };
                self.y = value;
                self.set_nz(value);
            }
            0xBF => {
                self.dummy_read(bus);
                let value = self.load(bus, self.x);
                self.x = self.x.wrapping_add(1);
                bus.idle();
                self.a = value;
                self.set_nz(value);
            }

            // Transfers between registers
            0x5D => self.x = self.transfer(bus, self.a),
            0x7D => self.a = self.transfer(bus, self.x),
            0x9D => self.x = self.transfer(bus, self.sp),
            0xBD => {
                self.dummy_read(bus);
                self.sp = self.x;
            }
            0xDD => self.a = self.transfer(bus, self.y),
            0xFD => self.y = self.transfer(bus, self.a),

            // Multiplication, division, and decimal adjustment
            0xCF => {
                self.dummy_read(bus);
                for _ in 0..7 {
                    bus.idle();
                }
                self.set_ya(self.y as u16 * self.a as u16);
                self.set_nz(self.y);
            }
            0x9E => {
                self.dummy_read(bus);
                for _ in 0..10 {
                    bus.idle();
                }
                self.divide();
            }
            0x9F => {
                self.dummy_read(bus);
                for _ in 0..3 {
                    bus.idle();
                }
                self.a = self.a.rotate_left(4);
                self.set_nz(self.a);
            }
            0xDF => {
                self.dummy_read(bus);
                bus.idle();
                if self.psw & CARRY != 0 || self.a > 0x99 {
                    self.a = self.a.wrapping_add(0x60);
                    self.psw |= CARRY;
                }
                if self.psw & HALF_CARRY != 0 || self.a & 0x0F > 0x09 {
                    self.a = self.a.wrapping_add(0x06);
                }
                self.set_nz(self.a);
            }
            0xBE => {
                self.dummy_read(bus);
                bus.idle();
                if self.psw & CARRY == 0 || self.a > 0x99 {
                    self.a = self.a.wrapping_sub(0x60);
                    self.psw &= !CARRY;
                }
                if self.psw & HALF_CARRY == 0 || self.a & 0x0F > 0x09 {
                    self.a = self.a.wrapping_sub(0x06);
                }
                self.set_nz(self.a);
            }

            // SLEEP and STOP
            0xEF | 0xFF => {
                self.dummy_read(bus);
                bus.idle();
                self.stopped = true;
            }

            _ => unreachable!("opcode {opcode:02X} is handled by step"),
        }
    }

    /// DIV divides YA by X, into a quotient in A and remainder in Y. It
    /// works a bit at a time, and when the quotient doesn't fit in 9 bits,
    /// it gives odd results, which are reproduced here.
    fn divide(&mut self) {
        let ya = self.ya() as u32;
        let x = self.x as u32;
        let y = self.y as u32;
        self.flag(HALF_CARRY, y & 0x0F >= x & 0x0F);
        self.flag(OVERFLOW, y >= x);
        if y < x << 1 {
            self.a = (ya / x) as u8;
            self.y = (ya % x) as u8;
        } else {
            self.a = (255 - (ya - (x << 9)) / (256 - x)) as u8;
            self.y = (x + (ya - (x << 9)) % (256 - x)) as u8;
        }
        self.set_nz(self.a);
    }
}
