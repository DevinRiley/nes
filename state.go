package nes

import (
	"errors"
	"fmt"
	"hash/crc32"
	"reflect"
	"unsafe"
)

// State is a snapshot of everything in a console that changes as it runs:
// the CPU, PPU, APU, RAM, controllers, and the cartridge's RAM and mapper
// registers. Loading it puts the console back exactly where it was, so
// running it with the same input produces the same frames.
//
// Each part of the console keeps its state in a struct of plain data, so
// saving and loading are just copies, fast enough to do every frame for
// rollback netplay. MarshalBinary turns a State into bytes for saving to
// a file or sending over the network.
type State struct {
	game uint32 // a checksum of the ROM, so a state only loads into its game

	cpu    cpuState
	ppu    ppuState
	apu    apuState
	bus    busState
	mapper mapperState
}

// SaveState copies the console's state into state. It doesn't allocate,
// so one State can be reused for every save.
func (c *Console) SaveState(state *State) {
	c.syncPPU()
	state.game = c.game
	state.cpu = c.CPU.cpuState
	state.ppu = c.PPU.ppuState
	state.apu = c.APU.apuState
	state.bus = c.Bus.busState
	c.Bus.Mapper.saveState(&state.mapper)
}

// LoadState restores a state saved from a console running the same game.
func (c *Console) LoadState(state *State) error {
	if state.game != c.game {
		return errors.New("the state is from a different game")
	}
	c.CPU.cpuState = state.cpu
	c.PPU.ppuState = state.ppu
	c.APU.apuState = state.apu
	c.Bus.busState = state.bus
	c.Bus.Mapper.loadState(&state.mapper)
	// the state was saved with the PPU caught up
	c.ppuDue = c.PPU.dots
	c.ppuSafe = 0
	return nil
}

// gameChecksum identifies a ROM by its PRG and CHR data.
func gameChecksum(rom *ROM) uint32 {
	return crc32.Update(crc32.ChecksumIEEE(rom.PRGData), crc32.IEEETable, rom.CHRData)
}

// A State is encoded as this header, a checksum of the layout of State,
// then every field in order. If State's fields change, the layout checksum
// changes too, so an old file is rejected instead of being misread.
const stateHeader = "NESSTATE"

var stateLayout = layoutChecksum(reflect.TypeOf(State{}))

// MarshalBinary encodes the state as bytes.
func (s *State) MarshalBinary() ([]byte, error) {
	data := make([]byte, 0, len(stateHeader)+4+int(unsafe.Sizeof(*s)))
	data = append(data, stateHeader...)
	data = appendUint(data, uint64(stateLayout), 4)
	return encodeValue(data, reflect.ValueOf(s).Elem()), nil
}

// UnmarshalBinary decodes a state encoded by MarshalBinary.
func (s *State) UnmarshalBinary(data []byte) error {
	header := len(stateHeader) + 4
	if len(data) < header || string(data[:len(stateHeader)]) != stateHeader {
		return errors.New("not a save state")
	}
	if uint32(readUint(data[len(stateHeader):], 4)) != stateLayout {
		return errors.New("the save state is from an incompatible version of the emulator")
	}

	var decoded State
	rest, err := decodeValue(data[header:], reflect.ValueOf(&decoded).Elem())
	if err != nil {
		return err
	}
	if len(rest) != 0 {
		return fmt.Errorf("%d bytes left over after the save state", len(rest))
	}
	*s = decoded
	return nil
}

// Checksum returns a checksum of everything in the state, which netplay
// can compare between players to make sure their games haven't diverged.
func (s *State) Checksum() uint32 {
	data, _ := s.MarshalBinary()
	return crc32.ChecksumIEEE(data)
}

// The encoding walks the state with reflection. Every type in it is plain
// data: booleans, integers, arrays, and structs, many with unexported
// fields, which reflection can only set through unsafe. Integers are
// little endian, with int and uint as 64 bits so the encoding is the same
// on every platform.

// field returns field i of the struct v, readable and settable even if
// it's unexported. v must be addressable.
func field(v reflect.Value, i int) reflect.Value {
	f := v.Field(i)
	return reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem()
}

func intSize(t reflect.Type) int {
	if t.Kind() == reflect.Int || t.Kind() == reflect.Uint {
		return 8
	}
	return int(t.Size())
}

func encodeValue(data []byte, v reflect.Value) []byte {
	switch v.Kind() {
	case reflect.Bool:
		if v.Bool() {
			return append(data, 1)
		}
		return append(data, 0)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return appendUint(data, uint64(v.Int()), intSize(v.Type()))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return appendUint(data, v.Uint(), intSize(v.Type()))
	case reflect.Array:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			return append(data, v.Slice(0, v.Len()).Bytes()...)
		}
		for i := 0; i < v.Len(); i++ {
			data = encodeValue(data, v.Index(i))
		}
		return data
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			data = encodeValue(data, field(v, i))
		}
		return data
	default:
		// a test makes sure this can't happen
		panic(fmt.Sprintf("save states can't hold a %s", v.Type()))
	}
}

func decodeValue(data []byte, v reflect.Value) ([]byte, error) {
	switch v.Kind() {
	case reflect.Bool:
		if len(data) < 1 {
			return nil, errors.New("the save state is cut short")
		}
		v.SetBool(data[0] != 0)
		return data[1:], nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		size := intSize(v.Type())
		if len(data) < size {
			return nil, errors.New("the save state is cut short")
		}
		value := readUint(data, size)
		if v.Kind() >= reflect.Uint {
			v.SetUint(value)
		} else {
			// sign extend
			shift := 64 - 8*size
			v.SetInt(int64(value<<shift) >> shift)
		}
		return data[size:], nil
	case reflect.Array:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			if len(data) < v.Len() {
				return nil, errors.New("the save state is cut short")
			}
			copy(v.Slice(0, v.Len()).Bytes(), data)
			return data[v.Len():], nil
		}
		var err error
		for i := 0; i < v.Len() && err == nil; i++ {
			data, err = decodeValue(data, v.Index(i))
		}
		return data, err
	case reflect.Struct:
		var err error
		for i := 0; i < v.NumField() && err == nil; i++ {
			data, err = decodeValue(data, field(v, i))
		}
		return data, err
	default:
		panic(fmt.Sprintf("save states can't hold a %s", v.Type()))
	}
}

func appendUint(data []byte, value uint64, size int) []byte {
	for i := 0; i < size; i++ {
		data = append(data, byte(value>>(8*i)))
	}
	return data
}

func readUint(data []byte, size int) uint64 {
	var value uint64
	for i := 0; i < size; i++ {
		value |= uint64(data[i]) << (8 * i)
	}
	return value
}

// layoutChecksum returns a checksum of a type's structure: its fields'
// names and types, recursively.
func layoutChecksum(t reflect.Type) uint32 {
	var describe func(t reflect.Type) string
	describe = func(t reflect.Type) string {
		switch t.Kind() {
		case reflect.Array:
			return fmt.Sprintf("[%d]%s", t.Len(), describe(t.Elem()))
		case reflect.Struct:
			s := "{"
			for i := 0; i < t.NumField(); i++ {
				s += t.Field(i).Name + " " + describe(t.Field(i).Type) + ";"
			}
			return s + "}"
		default:
			return fmt.Sprintf("%s(%d)", t.Kind(), intSize(t))
		}
	}
	return crc32.ChecksumIEEE([]byte(describe(t)))
}
