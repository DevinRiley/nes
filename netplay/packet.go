package netplay

import (
	"encoding/binary"
	"errors"
)

// packet is what a player sends the other every frame. It's small: 23
// bytes, plus a byte per input.
type packet struct {
	// The sender's inputs, starting at firstFrame: all the ones the other
	// player hasn't acknowledged yet, so that a lost packet doesn't matter
	firstFrame int
	inputs     []byte

	// The sender has the other player's inputs for frames before ack
	ack int

	// The sender's next frame, and how many frames it thinks it's ahead of
	// the other player
	frame     int
	advantage int

	// The sender's latest checksum, if it has one
	checksum checksum
}

const (
	packetVersion = 1
	headerSize    = 22
)

var errBadPacket = errors.New("netplay: bad packet")

// encode lays the packet out as:
//
//	version     1 byte
//	firstFrame  4 bytes
//	ack         4 bytes
//	frame       4 bytes
//	advantage   1 byte, signed
//	checksum    4 bytes frame (0xFFFFFFFF for none), 4 bytes checksum
//	count       1 byte
//	inputs      count bytes
//
// Numbers are little endian.
func (p *packet) encode() []byte {
	data := make([]byte, headerSize, headerSize+len(p.inputs))
	data[0] = packetVersion
	binary.LittleEndian.PutUint32(data[1:], uint32(p.firstFrame))
	binary.LittleEndian.PutUint32(data[5:], uint32(p.ack))
	binary.LittleEndian.PutUint32(data[9:], uint32(p.frame))
	data[13] = byte(int8(clamp(p.advantage, -128, 127)))
	binary.LittleEndian.PutUint32(data[14:], uint32(p.checksum.frame))
	binary.LittleEndian.PutUint32(data[18:], p.checksum.value)
	data = append(data, byte(len(p.inputs)))
	return append(data, p.inputs...)
}

func (p *packet) decode(data []byte) error {
	if len(data) < headerSize+1 || data[0] != packetVersion {
		return errBadPacket
	}
	count := int(data[headerSize])
	if len(data) != headerSize+1+count {
		return errBadPacket
	}

	p.firstFrame = int(binary.LittleEndian.Uint32(data[1:]))
	p.ack = int(binary.LittleEndian.Uint32(data[5:]))
	p.frame = int(binary.LittleEndian.Uint32(data[9:]))
	p.advantage = int(int8(data[13]))
	p.checksum.frame = int(int32(binary.LittleEndian.Uint32(data[14:])))
	p.checksum.value = binary.LittleEndian.Uint32(data[18:])
	p.inputs = data[headerSize+1:]
	return nil
}

func clamp(value, low, high int) int {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}
