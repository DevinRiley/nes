import assert from "node:assert/strict";
import { test } from "node:test";
import { decodePacket, encodePacket, type Packet } from "./packet.js";

const packet: Packet = {
  firstFrame: 1234567,
  inputs: [1, 2, 3, 255],
  ack: 1234500,
  frame: 1234570,
  advantage: -3,
  checksum: { frame: 1234530, value: 0xdeadbeef },
};

const hex = (data: Uint8Array) => Buffer.from(data).toString("hex");

test("1-byte packets are encoded as the Go netplay package encodes them", () => {
  // from Go's packet.encode, for the same packets
  assert.equal(hex(encodePacket(packet, 1)), "0187d6120044d612008ad61200fd62d61200efbeadde04010203ff");
  const none = { ...packet, firstFrame: 0, inputs: [], ack: 0, frame: 0, advantage: 0, checksum: { frame: -1, value: 0 } };
  assert.equal(hex(encodePacket(none, 1)), "0100000000000000000000000000ffffffff0000000000");
});

test("packets round trip, with 1 and 2 byte inputs", () => {
  assert.deepEqual(decodePacket(encodePacket(packet, 1), 1), packet);
  const wide = { ...packet, inputs: [0x8000, 0x1234, 0xffff] };
  assert.deepEqual(decodePacket(encodePacket(wide, 2), 2), wide);
});

test("garbled packets, or the wrong version, are rejected", () => {
  const good = encodePacket(packet, 1);
  for (const bad of [new Uint8Array(), new Uint8Array([1]), new Uint8Array([...good, 0]), new Uint8Array([99, 0, 0])]) {
    assert.equal(decodePacket(bad, 1), undefined);
  }
  // a 1-byte packet isn't a 2-byte one
  assert.equal(decodePacket(good, 2), undefined);
});
