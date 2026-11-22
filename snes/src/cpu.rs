//! The SNES's CPU, a Ricoh 5A22, is built around a WDC 65C816: a 16-bit
//! descendant of the NES's 6502, with a 24-bit address space of 256 banks of
//! 64KB. It starts in emulation mode, where it acts like a 6502, and most
//! games switch it to native mode straight away, where the accumulator and
//! index registers can each be 8 or 16 bits wide, chosen by the M and X
//! flags.
//!
//! Every cycle is one call to the Bus: a read, a write, or an idle cycle
//! spent inside the CPU. On the SNES, how long a cycle takes depends on
//! what it accesses, so the bus can work out the timing, and run the rest
//! of the console in step.
//!
//! See: https://snes.nesdev.org/wiki/65C816 and the WDC W65C816S datasheet

/// What the CPU reads and writes through, a cycle at a time.
pub trait Bus {
    fn read(&mut self, address: u32) -> u8;
    fn write(&mut self, address: u32, value: u8);

    /// A cycle the CPU spends on its own, without using the bus
    fn idle(&mut self);
}

// The status register's flags
pub const CARRY: u8 = 0x01;
pub const ZERO: u8 = 0x02;
pub const IRQ_DISABLE: u8 = 0x04;
pub const DECIMAL: u8 = 0x08;
/// 8-bit index registers. In emulation mode, it's always set.
pub const INDEX_8: u8 = 0x10;
/// 8-bit accumulator and memory. In emulation mode, it's always set.
pub const MEMORY_8: u8 = 0x20;
pub const OVERFLOW: u8 = 0x40;
pub const NEGATIVE: u8 = 0x80;

// Where the CPU finds the address of the code to run for each interrupt,
// in native mode, and in emulation mode, where BRK shares IRQ's vector
const COP_VECTOR: u16 = 0xFFE4;
const BRK_VECTOR: u16 = 0xFFE6;
const COP_VECTOR_EMULATION: u16 = 0xFFF4;
const BRK_VECTOR_EMULATION: u16 = 0xFFFE;
const NMI_VECTOR: u16 = 0xFFEA;
const IRQ_VECTOR: u16 = 0xFFEE;
const NMI_VECTOR_EMULATION: u16 = 0xFFFA;
const IRQ_VECTOR_EMULATION: u16 = 0xFFFE;

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub struct Cpu {
    /// The accumulator. With 8-bit memory, only the low byte is used, and
    /// the high byte, called B, is kept.
    pub a: u16,
    /// The index registers. With 8-bit index registers, their high bytes
    /// are 0.
    pub x: u16,
    pub y: u16,
    /// The stack pointer, which is in bank 0. In emulation mode, it's in
    /// page 1, like the 6502's.
    pub s: u16,
    /// The direct page register: where in bank 0 direct page addressing,
    /// the 6502's zero page, points.
    pub d: u16,
    pub pc: u16,
    /// The program bank, which code runs from
    pub pbr: u8,
    /// The data bank, which most addresses for data are in
    pub dbr: u8,
    /// The status register: NVMXDIZC
    pub p: u8,
    /// Emulation mode, where the CPU acts like a 6502
    pub e: bool,

    /// WAI was run, and the CPU is waiting for an interrupt
    pub waiting: bool,
    /// STP was run, and the CPU has stopped until it's reset
    pub stopped: bool,

    /// A non-maskable interrupt is waiting to be run. The console sets it
    /// when its NMI line goes from high to low.
    pub nmi: bool,
    /// The IRQ line is low, asking for an interrupt, which runs unless the
    /// I flag is set.
    pub irq: bool,
}

/// Where an instruction's data is.
#[derive(Clone, Copy)]
enum Address {
    /// A 24-bit address, whose next byte is at the next address, even
    /// across banks
    Long(u32),
    /// An address in bank 0, whose next byte wraps around within the bank,
    /// like direct page and stack relative addresses
    Bank0(u16),
}

impl Address {
    /// The address of the byte offset bytes on.
    fn at(self, offset: u16) -> u32 {
        match self {
            Address::Long(address) => address.wrapping_add(offset as u32) & 0xFF_FFFF,
            Address::Bank0(address) => address.wrapping_add(offset) as u32,
        }
    }
}

/// The addressing modes, for instructions that take most of them. Each is
/// named for how it's written, e.g. DirectIndirectY is (dp),Y.
#[derive(Clone, Copy)]
enum Mode {
    Immediate,
    Direct,
    DirectX,
    DirectY,
    DirectIndirect,
    DirectXIndirect,
    DirectIndirectY,
    DirectLongIndirect,
    DirectLongIndirectY,
    Absolute,
    AbsoluteX,
    AbsoluteY,
    Long,
    LongX,
    StackRelative,
    StackRelativeIndirectY,
}

/// The addressing mode of the 8 instructions arranged in a regular pattern
/// in the opcodes ORA, AND, EOR, ADC, STA, LDA, CMP, and SBC: each takes 15
/// modes, chosen by the opcode's low 5 bits. STA's immediate mode would be
/// pointless, so it's BIT's instead.
fn group_1_mode(opcode: u8) -> Option<Mode> {
    if opcode == 0x89 {
        return None;
    }
    Some(match opcode & 0x1F {
        0x01 => Mode::DirectXIndirect,
        0x03 => Mode::StackRelative,
        0x05 => Mode::Direct,
        0x07 => Mode::DirectLongIndirect,
        0x09 => Mode::Immediate,
        0x0D => Mode::Absolute,
        0x0F => Mode::Long,
        0x11 => Mode::DirectIndirectY,
        0x12 => Mode::DirectIndirect,
        0x13 => Mode::StackRelativeIndirectY,
        0x15 => Mode::DirectX,
        0x17 => Mode::DirectLongIndirectY,
        0x19 => Mode::AbsoluteY,
        0x1D => Mode::AbsoluteX,
        0x1F => Mode::LongX,
        _ => return None,
    })
}

impl Cpu {
    pub fn new() -> Cpu {
        Cpu {
            s: 0x01FF,
            p: MEMORY_8 | INDEX_8 | IRQ_DISABLE,
            e: true,
            ..Cpu::default()
        }
    }

    /// Reset starts the CPU in emulation mode, at the address in the reset
    /// vector.
    pub fn reset<B: Bus>(&mut self, bus: &mut B) {
        *self = Cpu {
            a: self.a,
            x: self.x & 0xFF,
            y: self.y & 0xFF,
            s: 0x0100 | (self.s & 0xFF),
            ..Cpu::new()
        };
        for _ in 0..2 {
            bus.idle();
        }
        for _ in 0..3 {
            bus.read(self.s as u32);
            self.s = 0x0100 | (self.s.wrapping_sub(1) & 0xFF);
        }
        let low = bus.read(0xFFFC) as u16;
        self.pc = low | (bus.read(0xFFFD) as u16) << 8;
    }

    fn memory_8(&self) -> bool {
        self.p & MEMORY_8 != 0
    }

    fn index_8(&self) -> bool {
        self.p & INDEX_8 != 0
    }

    fn flag(&mut self, flag: u8, on: bool) {
        if on {
            self.p |= flag;
        } else {
            self.p &= !flag;
        }
    }

    /// Sets the status register, keeping it consistent: in emulation mode,
    /// M and X are always set, and with 8-bit index registers, their high
    /// bytes are 0.
    fn set_p(&mut self, p: u8) {
        self.p = p;
        if self.e {
            self.p |= MEMORY_8 | INDEX_8;
        }
        if self.index_8() {
            self.x &= 0xFF;
            self.y &= 0xFF;
        }
    }

    /// Sets N and Z for a result, 8 or 16 bits wide.
    fn set_nz(&mut self, value: u16, wide: bool) {
        if wide {
            self.flag(ZERO, value == 0);
            self.flag(NEGATIVE, value & 0x8000 != 0);
        } else {
            self.flag(ZERO, value & 0xFF == 0);
            self.flag(NEGATIVE, value & 0x80 != 0);
        }
    }

    /// Sets the accumulator, keeping its high byte if it's 8 bits wide.
    fn set_a(&mut self, value: u16) {
        if self.memory_8() {
            self.a = (self.a & 0xFF00) | (value & 0xFF);
        } else {
            self.a = value;
        }
        self.set_nz(value, !self.memory_8());
    }

    /// Sets an index register's value, as wide as the index registers are.
    fn index_value(&mut self, value: u16) -> u16 {
        let value = if self.index_8() { value & 0xFF } else { value };
        self.set_nz(value, !self.index_8());
        value
    }

    // Reading the instruction stream

    fn fetch<B: Bus>(&mut self, bus: &mut B) -> u8 {
        let value = bus.read((self.pbr as u32) << 16 | self.pc as u32);
        self.pc = self.pc.wrapping_add(1);
        value
    }

    fn fetch_16<B: Bus>(&mut self, bus: &mut B) -> u16 {
        let low = self.fetch(bus) as u16;
        low | (self.fetch(bus) as u16) << 8
    }

    fn fetch_24<B: Bus>(&mut self, bus: &mut B) -> u32 {
        let low = self.fetch_16(bus) as u32;
        low | (self.fetch(bus) as u32) << 16
    }

    /// Reads an immediate operand, 8 or 16 bits wide.
    fn fetch_immediate<B: Bus>(&mut self, bus: &mut B, wide: bool) -> u16 {
        if wide {
            self.fetch_16(bus)
        } else {
            self.fetch(bus) as u16
        }
    }

    // Reading and writing data

    fn read<B: Bus>(&mut self, bus: &mut B, address: Address, wide: bool) -> u16 {
        let low = bus.read(address.at(0)) as u16;
        if !wide {
            return low;
        }
        low | (bus.read(address.at(1)) as u16) << 8
    }

    fn write<B: Bus>(&mut self, bus: &mut B, address: Address, value: u16, wide: bool) {
        bus.write(address.at(0), value as u8);
        if wide {
            bus.write(address.at(1), (value >> 8) as u8);
        }
    }

    /// The address of a byte in the direct page. In emulation mode, with
    /// the direct page on a page boundary, it wraps around within the page,
    /// like the 6502's zero page.
    fn direct(&self, offset: u16) -> u16 {
        if self.e && self.d & 0xFF == 0 {
            self.d | (offset & 0xFF)
        } else {
            self.d.wrapping_add(offset)
        }
    }

    /// Fetches a direct page operand. With the direct page register not
    /// on a page boundary, adding it takes an extra cycle.
    fn fetch_direct<B: Bus>(&mut self, bus: &mut B) -> u16 {
        let offset = self.fetch(bus) as u16;
        if self.d & 0xFF != 0 {
            bus.idle();
        }
        offset
    }

    /// Reads a 16-bit pointer from the direct page.
    fn read_direct_pointer<B: Bus>(&mut self, bus: &mut B, offset: u16) -> u16 {
        let low = bus.read(self.direct(offset) as u32) as u16;
        low | (bus.read(self.direct(offset.wrapping_add(1)) as u32) as u16) << 8
    }

    /// Reads a 24-bit pointer from the direct page, which never wraps
    /// around within a page.
    fn read_direct_long_pointer<B: Bus>(&mut self, bus: &mut B, offset: u16) -> u32 {
        let address = Address::Bank0(self.d.wrapping_add(offset));
        let low = self.read(bus, address, true) as u32;
        low | (bus.read(address.at(2)) as u32) << 16
    }

    /// Adds an index register to an address, which takes an extra cycle if
    /// the index register is 16 bits wide, the address crosses into
    /// another page, or the instruction writes.
    fn index<B: Bus>(&mut self, bus: &mut B, base: u32, index: u16, write: bool) -> Address {
        let address = base.wrapping_add(index as u32) & 0xFF_FFFF;
        if write || !self.index_8() || (base ^ address) & 0xFF00 != 0 {
            bus.idle();
        }
        Address::Long(address)
    }

    /// Works out an instruction's address, for an addressing mode, reading
    /// its operand and pointers. write is whether the instruction writes,
    /// which affects the timing of indexed modes.
    fn address<B: Bus>(&mut self, bus: &mut B, mode: Mode, write: bool) -> Address {
        let data_bank = (self.dbr as u32) << 16;
        match mode {
            Mode::Immediate => unreachable!("immediate operands have no address"),
            Mode::Direct => {
                let offset = self.fetch_direct(bus);
                Address::Bank0(self.direct(offset))
            }
            Mode::DirectX | Mode::DirectY => {
                let offset = self.fetch_direct(bus);
                bus.idle();
                let index = if let Mode::DirectX = mode {
                    self.x
                } else {
                    self.y
                };
                Address::Bank0(self.direct(offset.wrapping_add(index)))
            }
            Mode::DirectIndirect => {
                let offset = self.fetch_direct(bus);
                Address::Long(data_bank | self.read_direct_pointer(bus, offset) as u32)
            }
            Mode::DirectXIndirect => {
                let offset = self.fetch_direct(bus);
                bus.idle();
                Address::Long(
                    data_bank | self.read_direct_pointer(bus, offset.wrapping_add(self.x)) as u32,
                )
            }
            Mode::DirectIndirectY => {
                let offset = self.fetch_direct(bus);
                let pointer = self.read_direct_pointer(bus, offset);
                self.index(bus, data_bank | pointer as u32, self.y, write)
            }
            Mode::DirectLongIndirect => {
                let offset = self.fetch_direct(bus);
                Address::Long(self.read_direct_long_pointer(bus, offset))
            }
            Mode::DirectLongIndirectY => {
                let offset = self.fetch_direct(bus);
                let pointer = self.read_direct_long_pointer(bus, offset);
                Address::Long(pointer.wrapping_add(self.y as u32) & 0xFF_FFFF)
            }
            Mode::Absolute => Address::Long(data_bank | self.fetch_16(bus) as u32),
            Mode::AbsoluteX | Mode::AbsoluteY => {
                let base = data_bank | self.fetch_16(bus) as u32;
                let index = if let Mode::AbsoluteX = mode {
                    self.x
                } else {
                    self.y
                };
                self.index(bus, base, index, write)
            }
            Mode::Long => Address::Long(self.fetch_24(bus)),
            Mode::LongX => {
                Address::Long(self.fetch_24(bus).wrapping_add(self.x as u32) & 0xFF_FFFF)
            }
            Mode::StackRelative => {
                let offset = self.fetch(bus) as u16;
                bus.idle();
                Address::Bank0(self.s.wrapping_add(offset))
            }
            Mode::StackRelativeIndirectY => {
                let offset = self.fetch(bus) as u16;
                bus.idle();
                let pointer = self.read(bus, Address::Bank0(self.s.wrapping_add(offset)), true);
                bus.idle();
                Address::Long((data_bank | pointer as u32).wrapping_add(self.y as u32) & 0xFF_FFFF)
            }
        }
    }

    /// Reads an instruction's operand: immediate, or from memory.
    fn operand<B: Bus>(&mut self, bus: &mut B, mode: Mode, wide: bool) -> u16 {
        if let Mode::Immediate = mode {
            return self.fetch_immediate(bus, wide);
        }
        let address = self.address(bus, mode, false);
        self.read(bus, address, wide)
    }

    // The stack

    /// Pushes a byte. In emulation mode, the stack wraps around within
    /// page 1.
    fn push<B: Bus>(&mut self, bus: &mut B, value: u8) {
        bus.write(self.s as u32, value);
        self.s = if self.e {
            0x0100 | (self.s.wrapping_sub(1) & 0xFF)
        } else {
            self.s.wrapping_sub(1)
        };
    }

    fn pull<B: Bus>(&mut self, bus: &mut B) -> u8 {
        self.s = if self.e {
            0x0100 | (self.s.wrapping_add(1) & 0xFF)
        } else {
            self.s.wrapping_add(1)
        };
        bus.read(self.s as u32)
    }

    fn push_16<B: Bus>(&mut self, bus: &mut B, value: u16) {
        self.push(bus, (value >> 8) as u8);
        self.push(bus, value as u8);
    }

    fn pull_16<B: Bus>(&mut self, bus: &mut B) -> u16 {
        let low = self.pull(bus) as u16;
        low | (self.pull(bus) as u16) << 8
    }

    /// The instructions the 65C816 added push and pull without wrapping
    /// around within page 1 in emulation mode. They leave the stack in
    /// page 1 afterwards, with stack_to_page_1.
    fn push_new<B: Bus>(&mut self, bus: &mut B, value: u8) {
        bus.write(self.s as u32, value);
        self.s = self.s.wrapping_sub(1);
    }

    fn pull_new<B: Bus>(&mut self, bus: &mut B) -> u8 {
        self.s = self.s.wrapping_add(1);
        bus.read(self.s as u32)
    }

    fn push_new_16<B: Bus>(&mut self, bus: &mut B, value: u16) {
        self.push_new(bus, (value >> 8) as u8);
        self.push_new(bus, value as u8);
    }

    fn pull_new_16<B: Bus>(&mut self, bus: &mut B) -> u16 {
        let low = self.pull_new(bus) as u16;
        low | (self.pull_new(bus) as u16) << 8
    }

    fn stack_to_page_1(&mut self) {
        if self.e {
            self.s = 0x0100 | (self.s & 0xFF);
        }
    }

    // Arithmetic

    fn add(&mut self, value: u16) {
        let a = self.a as i32;
        let value = value as i32;
        let carry = (self.p & CARRY) as i32;
        let decimal = self.p & DECIMAL != 0;
        if self.memory_8() {
            let (a, value) = (a & 0xFF, value & 0xFF);
            let mut result;
            if decimal {
                result = (a & 0x0F) + (value & 0x0F) + carry;
                if result > 0x09 {
                    result += 0x06;
                }
                let carry = (result > 0x0F) as i32;
                result = (a & 0xF0) + (value & 0xF0) + (carry << 4) + (result & 0x0F);
            } else {
                result = a + value + carry;
            }
            self.flag(OVERFLOW, !(a ^ value) & (a ^ result) & 0x80 != 0);
            if decimal && result > 0x9F {
                result += 0x60;
            }
            self.flag(CARRY, result > 0xFF);
            self.set_a(result as u16);
        } else {
            let mut result;
            if decimal {
                result = (a & 0x000F) + (value & 0x000F) + carry;
                if result > 0x0009 {
                    result += 0x0006;
                }
                let mut carry = (result > 0x000F) as i32;
                result = (a & 0x00F0) + (value & 0x00F0) + (carry << 4) + (result & 0x000F);
                if result > 0x009F {
                    result += 0x0060;
                }
                carry = (result > 0x00FF) as i32;
                result = (a & 0x0F00) + (value & 0x0F00) + (carry << 8) + (result & 0x00FF);
                if result > 0x09FF {
                    result += 0x0600;
                }
                carry = (result > 0x0FFF) as i32;
                result = (a & 0xF000) + (value & 0xF000) + (carry << 12) + (result & 0x0FFF);
            } else {
                result = a + value + carry;
            }
            self.flag(OVERFLOW, !(a ^ value) & (a ^ result) & 0x8000 != 0);
            if decimal && result > 0x9FFF {
                result += 0x6000;
            }
            self.flag(CARRY, result > 0xFFFF);
            self.set_a(result as u16);
        }
    }

    fn subtract(&mut self, value: u16) {
        let a = self.a as i32;
        let value = !value as i32;
        let carry = (self.p & CARRY) as i32;
        let decimal = self.p & DECIMAL != 0;
        if self.memory_8() {
            let (a, value) = (a & 0xFF, value & 0xFF);
            let mut result;
            if decimal {
                result = (a & 0x0F) + (value & 0x0F) + carry;
                if result <= 0x0F {
                    result -= 0x06;
                }
                let carry = (result > 0x0F) as i32;
                result = (a & 0xF0) + (value & 0xF0) + (carry << 4) + (result & 0x0F);
            } else {
                result = a + value + carry;
            }
            self.flag(OVERFLOW, !(a ^ value) & (a ^ result) & 0x80 != 0);
            if decimal && result <= 0xFF {
                result -= 0x60;
            }
            self.flag(CARRY, result > 0xFF);
            self.set_a(result as u16);
        } else {
            let value = value & 0xFFFF;
            let mut result;
            if decimal {
                result = (a & 0x000F) + (value & 0x000F) + carry;
                if result <= 0x000F {
                    result -= 0x0006;
                }
                let mut carry = (result > 0x000F) as i32;
                result = (a & 0x00F0) + (value & 0x00F0) + (carry << 4) + (result & 0x000F);
                if result <= 0x00FF {
                    result -= 0x0060;
                }
                carry = (result > 0x00FF) as i32;
                result = (a & 0x0F00) + (value & 0x0F00) + (carry << 8) + (result & 0x00FF);
                if result <= 0x0FFF {
                    result -= 0x0600;
                }
                carry = (result > 0x0FFF) as i32;
                result = (a & 0xF000) + (value & 0xF000) + (carry << 12) + (result & 0x0FFF);
            } else {
                result = a + value + carry;
            }
            self.flag(OVERFLOW, !(a ^ value) & (a ^ result) & 0x8000 != 0);
            if decimal && result <= 0xFFFF {
                result -= 0x6000;
            }
            self.flag(CARRY, result > 0xFFFF);
            self.set_a(result as u16);
        }
    }

    fn compare(&mut self, register: u16, value: u16, wide: bool) {
        let (register, value) = if wide {
            (register, value)
        } else {
            (register & 0xFF, value & 0xFF)
        };
        self.flag(CARRY, register >= value);
        self.set_nz(register.wrapping_sub(value), wide);
    }

    fn bit(&mut self, value: u16, wide: bool) {
        let (negative, overflow) = if wide { (0x8000, 0x4000) } else { (0x80, 0x40) };
        self.flag(NEGATIVE, value & negative != 0);
        self.flag(OVERFLOW, value & overflow != 0);
        self.bit_immediate(value, wide);
    }

    fn bit_immediate(&mut self, value: u16, wide: bool) {
        let mask = if wide { 0xFFFF } else { 0xFF };
        self.flag(ZERO, self.a & value & mask == 0);
    }

    // Shifts, rotates, increments, and decrements, on the accumulator or
    // memory

    fn shift_left(&mut self, value: u16, wide: bool, carry_in: bool) -> u16 {
        let top = if wide { 0x8000 } else { 0x80 };
        let result = value << 1 | carry_in as u16;
        self.flag(CARRY, value & top != 0);
        self.set_nz(result, wide);
        result
    }

    fn shift_right(&mut self, value: u16, wide: bool, carry_in: bool) -> u16 {
        let top = if wide { 0x8000 } else { 0x80 };
        let value = if wide { value } else { value & 0xFF };
        let result = value >> 1 | if carry_in { top } else { 0 };
        self.flag(CARRY, value & 1 != 0);
        self.set_nz(result, wide);
        result
    }

    fn modify_value(&mut self, operation: Modify, value: u16, wide: bool) -> u16 {
        let carry = self.p & CARRY != 0;
        match operation {
            Modify::Asl => self.shift_left(value, wide, false),
            Modify::Rol => self.shift_left(value, wide, carry),
            Modify::Lsr => self.shift_right(value, wide, false),
            Modify::Ror => self.shift_right(value, wide, carry),
            Modify::Inc => {
                let result = value.wrapping_add(1);
                self.set_nz(result, wide);
                result
            }
            Modify::Dec => {
                let result = value.wrapping_sub(1);
                self.set_nz(result, wide);
                result
            }
            Modify::Tsb => {
                self.bit_immediate(value, wide);
                value | self.a
            }
            Modify::Trb => {
                self.bit_immediate(value, wide);
                value & !self.a
            }
        }
    }

    /// Runs a read-modify-write instruction on memory, which writes a
    /// 16-bit result high byte first.
    fn modify<B: Bus>(&mut self, bus: &mut B, mode: Mode, operation: Modify) {
        let wide = !self.memory_8();
        let address = self.address(bus, mode, true);
        let value = self.read(bus, address, wide);
        bus.idle();
        let result = self.modify_value(operation, value, wide);
        if wide {
            bus.write(address.at(1), (result >> 8) as u8);
        }
        bus.write(address.at(0), result as u8);
    }

    fn modify_accumulator<B: Bus>(&mut self, bus: &mut B, operation: Modify) {
        bus.idle();
        let result = self.modify_value(operation, self.a, !self.memory_8());
        if self.memory_8() {
            self.a = (self.a & 0xFF00) | (result & 0xFF);
        } else {
            self.a = result;
        }
    }

    fn branch<B: Bus>(&mut self, bus: &mut B, taken: bool) {
        let offset = self.fetch(bus) as i8;
        if !taken {
            return;
        }
        bus.idle();
        let target = self.pc.wrapping_add(offset as u16);
        // in emulation mode, like the 6502, crossing into another page
        // takes another cycle
        if self.e && (target ^ self.pc) & 0xFF00 != 0 {
            bus.idle();
        }
        self.pc = target;
    }

    /// Runs BRK or COP, which push the return address and status, and run
    /// the code at an address in a vector.
    fn software_interrupt<B: Bus>(&mut self, bus: &mut B, vector: u16, emulation_vector: u16) {
        self.fetch(bus); // the signature byte, which the code can look at
        self.interrupt(bus, vector, emulation_vector, self.p);
    }

    /// Runs NMI or IRQ, which happen between instructions. Like BRK, they
    /// push the return address and status, but in emulation mode, the
    /// status has the B flag clear, so the code can tell them apart.
    fn hardware_interrupt<B: Bus>(&mut self, bus: &mut B, vector: u16, emulation_vector: u16) {
        // reading the next opcode, which isn't run yet
        bus.read((self.pbr as u32) << 16 | self.pc as u32);
        bus.idle();
        let p = if self.e { self.p & !0x10 } else { self.p };
        self.interrupt(bus, vector, emulation_vector, p);
    }

    fn interrupt<B: Bus>(&mut self, bus: &mut B, vector: u16, emulation_vector: u16, p: u8) {
        if !self.e {
            self.push(bus, self.pbr);
        }
        self.push_16(bus, self.pc);
        self.push(bus, p);
        self.p = (self.p | IRQ_DISABLE) & !DECIMAL;
        self.pbr = 0;
        let vector = if self.e { emulation_vector } else { vector };
        let low = bus.read(vector as u32) as u16;
        self.pc = low | (bus.read(vector as u32 + 1) as u16) << 8;
    }

    /// Runs MVN or MVP, which copy one byte of a block, and run again until
    /// the accumulator, the count of bytes left less 1, wraps around.
    fn block_move<B: Bus>(&mut self, bus: &mut B, step: u16) {
        let destination = self.fetch(bus);
        let source = self.fetch(bus);
        self.dbr = destination;
        let value = bus.read((source as u32) << 16 | self.x as u32);
        bus.write((destination as u32) << 16 | self.y as u32, value);
        bus.idle();
        bus.idle();
        self.x = self.x.wrapping_add(step);
        self.y = self.y.wrapping_add(step);
        if self.index_8() {
            self.x &= 0xFF;
            self.y &= 0xFF;
        }
        self.a = self.a.wrapping_sub(1);
        if self.a != 0xFFFF {
            self.pc = self.pc.wrapping_sub(3);
        }
    }

    /// Runs the next instruction.
    pub fn step<B: Bus>(&mut self, bus: &mut B) {
        if self.stopped {
            bus.idle();
            return;
        }
        if self.nmi {
            self.nmi = false;
            self.waiting = false;
            self.hardware_interrupt(bus, NMI_VECTOR, NMI_VECTOR_EMULATION);
            return;
        }
        if self.irq && self.p & IRQ_DISABLE == 0 {
            self.waiting = false;
            self.hardware_interrupt(bus, IRQ_VECTOR, IRQ_VECTOR_EMULATION);
            return;
        }
        if self.waiting {
            // an IRQ wakes WAI up, even with interrupts disabled, and then
            // the code carries on after it
            if self.irq {
                self.waiting = false;
            } else {
                bus.idle();
                return;
            }
        }

        let opcode = self.fetch(bus);
        if let Some(mode) = group_1_mode(opcode) {
            let wide = !self.memory_8();
            match opcode >> 5 {
                0 => {
                    let value = self.operand(bus, mode, wide);
                    self.set_a(self.a | value);
                }
                1 => {
                    let value = self.operand(bus, mode, wide);
                    self.set_a(self.a & value);
                }
                2 => {
                    let value = self.operand(bus, mode, wide);
                    self.set_a(self.a ^ value);
                }
                3 => {
                    let value = self.operand(bus, mode, wide);
                    self.add(value);
                }
                4 => {
                    let address = self.address(bus, mode, true);
                    self.write(bus, address, self.a, wide);
                }
                5 => {
                    let value = self.operand(bus, mode, wide);
                    self.set_a(value);
                }
                6 => {
                    let value = self.operand(bus, mode, wide);
                    self.compare(self.a, value, wide);
                }
                _ => {
                    let value = self.operand(bus, mode, wide);
                    self.subtract(value);
                }
            }
            return;
        }

        let memory_wide = !self.memory_8();
        let index_wide = !self.index_8();
        match opcode {
            // Shifts, rotates, increments, and decrements
            0x0A => self.modify_accumulator(bus, Modify::Asl),
            0x06 => self.modify(bus, Mode::Direct, Modify::Asl),
            0x0E => self.modify(bus, Mode::Absolute, Modify::Asl),
            0x16 => self.modify(bus, Mode::DirectX, Modify::Asl),
            0x1E => self.modify(bus, Mode::AbsoluteX, Modify::Asl),
            0x2A => self.modify_accumulator(bus, Modify::Rol),
            0x26 => self.modify(bus, Mode::Direct, Modify::Rol),
            0x2E => self.modify(bus, Mode::Absolute, Modify::Rol),
            0x36 => self.modify(bus, Mode::DirectX, Modify::Rol),
            0x3E => self.modify(bus, Mode::AbsoluteX, Modify::Rol),
            0x4A => self.modify_accumulator(bus, Modify::Lsr),
            0x46 => self.modify(bus, Mode::Direct, Modify::Lsr),
            0x4E => self.modify(bus, Mode::Absolute, Modify::Lsr),
            0x56 => self.modify(bus, Mode::DirectX, Modify::Lsr),
            0x5E => self.modify(bus, Mode::AbsoluteX, Modify::Lsr),
            0x6A => self.modify_accumulator(bus, Modify::Ror),
            0x66 => self.modify(bus, Mode::Direct, Modify::Ror),
            0x6E => self.modify(bus, Mode::Absolute, Modify::Ror),
            0x76 => self.modify(bus, Mode::DirectX, Modify::Ror),
            0x7E => self.modify(bus, Mode::AbsoluteX, Modify::Ror),
            0x1A => self.modify_accumulator(bus, Modify::Inc),
            0xE6 => self.modify(bus, Mode::Direct, Modify::Inc),
            0xEE => self.modify(bus, Mode::Absolute, Modify::Inc),
            0xF6 => self.modify(bus, Mode::DirectX, Modify::Inc),
            0xFE => self.modify(bus, Mode::AbsoluteX, Modify::Inc),
            0x3A => self.modify_accumulator(bus, Modify::Dec),
            0xC6 => self.modify(bus, Mode::Direct, Modify::Dec),
            0xCE => self.modify(bus, Mode::Absolute, Modify::Dec),
            0xD6 => self.modify(bus, Mode::DirectX, Modify::Dec),
            0xDE => self.modify(bus, Mode::AbsoluteX, Modify::Dec),
            0x04 => self.modify(bus, Mode::Direct, Modify::Tsb),
            0x0C => self.modify(bus, Mode::Absolute, Modify::Tsb),
            0x14 => self.modify(bus, Mode::Direct, Modify::Trb),
            0x1C => self.modify(bus, Mode::Absolute, Modify::Trb),

            // BIT
            0x89 => {
                let value = self.fetch_immediate(bus, memory_wide);
                self.bit_immediate(value, memory_wide);
            }
            0x24 | 0x2C | 0x34 | 0x3C => {
                let mode = match opcode {
                    0x24 => Mode::Direct,
                    0x2C => Mode::Absolute,
                    0x34 => Mode::DirectX,
                    _ => Mode::AbsoluteX,
                };
                let value = self.operand(bus, mode, memory_wide);
                self.bit(value, memory_wide);
            }

            // Loads, stores, and compares with the index registers
            0xA2 | 0xA6 | 0xAE | 0xB6 | 0xBE => {
                let mode = match opcode {
                    0xA2 => Mode::Immediate,
                    0xA6 => Mode::Direct,
                    0xAE => Mode::Absolute,
                    0xB6 => Mode::DirectY,
                    _ => Mode::AbsoluteY,
                };
                let value = self.operand(bus, mode, index_wide);
                self.x = self.index_value(value);
            }
            0xA0 | 0xA4 | 0xAC | 0xB4 | 0xBC => {
                let mode = match opcode {
                    0xA0 => Mode::Immediate,
                    0xA4 => Mode::Direct,
                    0xAC => Mode::Absolute,
                    0xB4 => Mode::DirectX,
                    _ => Mode::AbsoluteX,
                };
                let value = self.operand(bus, mode, index_wide);
                self.y = self.index_value(value);
            }
            0x86 | 0x8E | 0x96 => {
                let mode = match opcode {
                    0x86 => Mode::Direct,
                    0x8E => Mode::Absolute,
                    _ => Mode::DirectY,
                };
                let address = self.address(bus, mode, true);
                self.write(bus, address, self.x, index_wide);
            }
            0x84 | 0x8C | 0x94 => {
                let mode = match opcode {
                    0x84 => Mode::Direct,
                    0x8C => Mode::Absolute,
                    _ => Mode::DirectX,
                };
                let address = self.address(bus, mode, true);
                self.write(bus, address, self.y, index_wide);
            }
            0x64 | 0x74 | 0x9C | 0x9E => {
                let mode = match opcode {
                    0x64 => Mode::Direct,
                    0x74 => Mode::DirectX,
                    0x9C => Mode::Absolute,
                    _ => Mode::AbsoluteX,
                };
                let address = self.address(bus, mode, true);
                self.write(bus, address, 0, memory_wide);
            }
            0xE0 | 0xE4 | 0xEC => {
                let mode = match opcode {
                    0xE0 => Mode::Immediate,
                    0xE4 => Mode::Direct,
                    _ => Mode::Absolute,
                };
                let value = self.operand(bus, mode, index_wide);
                self.compare(self.x, value, index_wide);
            }
            0xC0 | 0xC4 | 0xCC => {
                let mode = match opcode {
                    0xC0 => Mode::Immediate,
                    0xC4 => Mode::Direct,
                    _ => Mode::Absolute,
                };
                let value = self.operand(bus, mode, index_wide);
                self.compare(self.y, value, index_wide);
            }

            // Branches
            0x10 => self.branch(bus, self.p & NEGATIVE == 0),
            0x30 => self.branch(bus, self.p & NEGATIVE != 0),
            0x50 => self.branch(bus, self.p & OVERFLOW == 0),
            0x70 => self.branch(bus, self.p & OVERFLOW != 0),
            0x90 => self.branch(bus, self.p & CARRY == 0),
            0xB0 => self.branch(bus, self.p & CARRY != 0),
            0xD0 => self.branch(bus, self.p & ZERO == 0),
            0xF0 => self.branch(bus, self.p & ZERO != 0),
            0x80 => self.branch(bus, true),
            0x82 => {
                let offset = self.fetch_16(bus);
                bus.idle();
                self.pc = self.pc.wrapping_add(offset);
            }

            // Flags
            0x18 | 0x38 | 0x58 | 0x78 | 0xB8 | 0xD8 | 0xF8 => {
                bus.idle();
                match opcode {
                    0x18 => self.p &= !CARRY,
                    0x38 => self.p |= CARRY,
                    0x58 => self.p &= !IRQ_DISABLE,
                    0x78 => self.p |= IRQ_DISABLE,
                    0xB8 => self.p &= !OVERFLOW,
                    0xD8 => self.p &= !DECIMAL,
                    _ => self.p |= DECIMAL,
                }
            }
            0xC2 => {
                let flags = self.fetch(bus);
                bus.idle();
                self.set_p(self.p & !flags);
            }
            0xE2 => {
                let flags = self.fetch(bus);
                bus.idle();
                self.set_p(self.p | flags);
            }
            0xFB => {
                // XCE swaps the carry and emulation flags
                bus.idle();
                let carry = self.p & CARRY != 0;
                self.flag(CARRY, self.e);
                self.e = carry;
                if self.e {
                    self.s = 0x0100 | (self.s & 0xFF);
                }
                self.set_p(self.p);
            }

            // Transfers between registers
            0xAA => {
                bus.idle();
                self.x = self.index_value(self.a);
            }
            0xA8 => {
                bus.idle();
                self.y = self.index_value(self.a);
            }
            0x8A => {
                bus.idle();
                self.set_a(self.x);
            }
            0x98 => {
                bus.idle();
                self.set_a(self.y);
            }
            0x9B => {
                bus.idle();
                self.y = self.index_value(self.x);
            }
            0xBB => {
                bus.idle();
                self.x = self.index_value(self.y);
            }
            0x9A => {
                bus.idle();
                self.s = if self.e {
                    0x0100 | (self.x & 0xFF)
                } else {
                    self.x
                };
            }
            0xBA => {
                bus.idle();
                self.x = self.index_value(self.s);
            }
            0x1B => {
                bus.idle();
                self.s = if self.e {
                    0x0100 | (self.a & 0xFF)
                } else {
                    self.a
                };
            }
            0x3B => {
                bus.idle();
                self.a = self.s;
                self.set_nz(self.a, true);
            }
            0x5B => {
                bus.idle();
                self.d = self.a;
                self.set_nz(self.d, true);
            }
            0x7B => {
                bus.idle();
                self.a = self.d;
                self.set_nz(self.a, true);
            }
            0xEB => {
                // XBA swaps the accumulator's bytes
                bus.idle();
                bus.idle();
                self.a = self.a.rotate_left(8);
                self.set_nz(self.a, false);
            }

            // Incrementing and decrementing the index registers
            0xE8 => {
                bus.idle();
                self.x = self.index_value(self.x.wrapping_add(1));
            }
            0xC8 => {
                bus.idle();
                self.y = self.index_value(self.y.wrapping_add(1));
            }
            0xCA => {
                bus.idle();
                self.x = self.index_value(self.x.wrapping_sub(1));
            }
            0x88 => {
                bus.idle();
                self.y = self.index_value(self.y.wrapping_sub(1));
            }

            // The stack
            0x48 => {
                bus.idle();
                if memory_wide {
                    self.push_16(bus, self.a);
                } else {
                    self.push(bus, self.a as u8);
                }
            }
            0xDA | 0x5A => {
                bus.idle();
                let value = if opcode == 0xDA { self.x } else { self.y };
                if index_wide {
                    self.push_16(bus, value);
                } else {
                    self.push(bus, value as u8);
                }
            }
            0x08 => {
                bus.idle();
                self.push(bus, self.p);
            }
            0x8B => {
                bus.idle();
                self.push(bus, self.dbr);
            }
            0x4B => {
                bus.idle();
                self.push(bus, self.pbr);
            }
            0x0B => {
                bus.idle();
                self.push_new_16(bus, self.d);
                self.stack_to_page_1();
            }
            0x68 => {
                bus.idle();
                bus.idle();
                let value = if memory_wide {
                    self.pull_16(bus)
                } else {
                    self.pull(bus) as u16
                };
                self.set_a(value);
            }
            0xFA | 0x7A => {
                bus.idle();
                bus.idle();
                let value = if index_wide {
                    self.pull_16(bus)
                } else {
                    self.pull(bus) as u16
                };
                let value = self.index_value(value);
                if opcode == 0xFA {
                    self.x = value;
                } else {
                    self.y = value;
                }
            }
            0x28 => {
                bus.idle();
                bus.idle();
                let p = self.pull(bus);
                self.set_p(p);
            }
            0xAB => {
                bus.idle();
                bus.idle();
                self.dbr = self.pull_new(bus);
                self.set_nz(self.dbr as u16, false);
                self.stack_to_page_1();
            }
            0x2B => {
                bus.idle();
                bus.idle();
                self.d = self.pull_new_16(bus);
                self.set_nz(self.d, true);
                self.stack_to_page_1();
            }
            0xF4 => {
                let value = self.fetch_16(bus);
                self.push_new_16(bus, value);
                self.stack_to_page_1();
            }
            0xD4 => {
                // a new instruction, so its pointer doesn't wrap around
                // within the page in emulation mode
                let offset = self.fetch_direct(bus);
                let value = self.read(bus, Address::Bank0(self.d.wrapping_add(offset)), true);
                self.push_new_16(bus, value);
                self.stack_to_page_1();
            }
            0x62 => {
                let offset = self.fetch_16(bus);
                bus.idle();
                self.push_new_16(bus, self.pc.wrapping_add(offset));
                self.stack_to_page_1();
            }

            // Jumps, calls, and returns
            0x4C => self.pc = self.fetch_16(bus),
            0x5C => {
                let address = self.fetch_24(bus);
                self.pc = address as u16;
                self.pbr = (address >> 16) as u8;
            }
            0x6C => {
                let pointer = self.fetch_16(bus);
                self.pc = self.read(bus, Address::Bank0(pointer), true);
            }
            0x7C => {
                let pointer = self.fetch_16(bus).wrapping_add(self.x);
                bus.idle();
                let bank = (self.pbr as u32) << 16;
                let low = bus.read(bank | pointer as u32) as u16;
                self.pc = low | (bus.read(bank | pointer.wrapping_add(1) as u32) as u16) << 8;
            }
            0xDC => {
                let pointer = Address::Bank0(self.fetch_16(bus));
                self.pc = self.read(bus, pointer, true);
                self.pbr = bus.read(pointer.at(2));
            }
            0x20 => {
                let address = self.fetch_16(bus);
                bus.idle();
                self.push_16(bus, self.pc.wrapping_sub(1));
                self.pc = address;
            }
            0x22 => {
                let address = self.fetch_16(bus);
                self.push_new(bus, self.pbr);
                bus.idle();
                let bank = self.fetch(bus);
                self.push_new_16(bus, self.pc.wrapping_sub(1));
                self.pc = address;
                self.pbr = bank;
                self.stack_to_page_1();
            }
            0xFC => {
                let low = self.fetch(bus) as u16;
                self.push_new_16(bus, self.pc);
                let pointer = (low | (self.fetch(bus) as u16) << 8).wrapping_add(self.x);
                bus.idle();
                let bank = (self.pbr as u32) << 16;
                let low = bus.read(bank | pointer as u32) as u16;
                self.pc = low | (bus.read(bank | pointer.wrapping_add(1) as u32) as u16) << 8;
                self.stack_to_page_1();
            }
            0x60 => {
                bus.idle();
                bus.idle();
                self.pc = self.pull_16(bus).wrapping_add(1);
                bus.idle();
            }
            0x6B => {
                bus.idle();
                bus.idle();
                self.pc = self.pull_new_16(bus).wrapping_add(1);
                self.pbr = self.pull_new(bus);
                self.stack_to_page_1();
            }
            0x40 => {
                bus.idle();
                bus.idle();
                let p = self.pull(bus);
                self.set_p(p);
                self.pc = self.pull_16(bus);
                if !self.e {
                    self.pbr = self.pull(bus);
                }
            }

            // Interrupts
            0x00 => self.software_interrupt(bus, BRK_VECTOR, BRK_VECTOR_EMULATION),
            0x02 => self.software_interrupt(bus, COP_VECTOR, COP_VECTOR_EMULATION),

            // Block moves
            0x54 => self.block_move(bus, 1),
            0x44 => self.block_move(bus, 0xFFFF),

            // Everything else
            0xEA => bus.idle(),
            0x42 => {
                // WDM, reserved for a future instruction, is a 2 byte NOP
                // that skips its second byte without reading it
                bus.idle();
                self.pc = self.pc.wrapping_add(1);
            }
            0xCB => {
                bus.idle();
                bus.idle();
                self.waiting = true;
            }
            0xDB => {
                bus.idle();
                bus.idle();
                self.stopped = true;
            }
            _ => unreachable!("opcode {opcode:02X} is in group 1"),
        }
    }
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
    Tsb,
    Trb,
}
