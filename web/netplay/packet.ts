// What a player sends the other every frame. It's the same layout as the
// Go netplay package's (netplay/packet.go), so they could play each other,
// with version 1 for 1-byte inputs, like the NES's, and 2 for 2-byte
// inputs, like the SNES's:
//
//   version     1 byte
//   firstFrame  4 bytes
//   ack         4 bytes
//   frame       4 bytes
//   advantage   1 byte, signed
//   checksum    4 bytes frame (0xFFFFFFFF for none), 4 bytes checksum
//   count       1 byte
//   inputs      count inputs, 1 or 2 bytes each
//
// Numbers are little endian.

/** A checksum of the state at the start of a frame, or frame -1 for none. */
export interface Checksum {
  frame: number;
  value: number;
}

export interface Packet {
  /** The sender's inputs, starting at firstFrame: all the ones the other player hasn't acknowledged yet, so that a lost packet doesn't matter */
  firstFrame: number;
  inputs: number[];
  /** The sender has the other player's inputs for frames before ack */
  ack: number;
  /** The sender's next frame, and how many frames it thinks it's ahead of the other player */
  frame: number;
  advantage: number;
  /** The sender's latest checksum, if it has one */
  checksum: Checksum;
}

const HEADER_SIZE = 22;

/** The packet versions for 1 and 2 byte inputs */
function version(inputBytes: 1 | 2): number {
  return inputBytes;
}

export function encodePacket(packet: Packet, inputBytes: 1 | 2): Uint8Array<ArrayBuffer> {
  const data = new Uint8Array(HEADER_SIZE + 1 + packet.inputs.length * inputBytes);
  const view = new DataView(data.buffer);
  data[0] = version(inputBytes);
  view.setUint32(1, packet.firstFrame, true);
  view.setUint32(5, packet.ack, true);
  view.setUint32(9, packet.frame, true);
  view.setInt8(13, Math.max(-128, Math.min(127, packet.advantage)));
  view.setInt32(14, packet.checksum.frame, true);
  view.setUint32(18, packet.checksum.value, true);
  data[HEADER_SIZE] = packet.inputs.length;
  packet.inputs.forEach((input, i) => {
    const at = HEADER_SIZE + 1 + i * inputBytes;
    if (inputBytes === 1) {
      view.setUint8(at, input);
    } else {
      view.setUint16(at, input, true);
    }
  });
  return data;
}

/** Decodes a packet, or returns undefined if it isn't one, or is garbled. */
export function decodePacket(data: Uint8Array, inputBytes: 1 | 2): Packet | undefined {
  if (data.length < HEADER_SIZE + 1 || data[0] !== version(inputBytes)) {
    return undefined;
  }
  const count = data[HEADER_SIZE];
  if (data.length !== HEADER_SIZE + 1 + count * inputBytes) {
    return undefined;
  }
  const view = new DataView(data.buffer, data.byteOffset, data.byteLength);
  const inputs = [];
  for (let i = 0; i < count; i++) {
    const at = HEADER_SIZE + 1 + i * inputBytes;
    inputs.push(inputBytes === 1 ? view.getUint8(at) : view.getUint16(at, true));
  }
  return {
    firstFrame: view.getUint32(1, true),
    ack: view.getUint32(5, true),
    frame: view.getUint32(9, true),
    advantage: view.getInt8(13),
    checksum: { frame: view.getInt32(14, true), value: view.getUint32(18, true) },
    inputs,
  };
}
