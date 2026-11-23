// Plays through the real relay server: needs one running, as the dev
// server runs it, at RELAY_URL, e.g.
//
//   RELAY_URL=ws://localhost:8080/relay npm test
//
// and skips without it.

import assert from "node:assert/strict";
import { test } from "node:test";
import { gameId, Relay } from "./relay.js";

const url = process.env.RELAY_URL;

test("two players connect, the host lends its ROM, and packets pass both ways", { skip: !url && "no RELAY_URL" }, async () => {
  // bigger than a chunk, and not a multiple of one
  const rom = new Uint8Array(100_000).map((_, i) => (i * 31) & 0xff);
  const host = await Relay.connect({ url: url!, console: "test", game: gameId(rom), inputDelay: 4 });
  assert.match(host.room, /^[A-Z]{4}$/);
  assert.equal(host.player, 0);

  // the player joining borrows the ROM
  const guest = await Relay.connect({ url: url!, console: "test", room: host.room });
  assert.equal(guest.player, 1);
  const [lent, borrowed] = await Promise.all([host.waitForStart(rom), guest.waitForStart()]);
  assert.equal(lent, rom);
  assert.deepEqual(borrowed, rom);
  assert.equal(host.inputDelay, 4);
  assert.equal(guest.inputDelay, 4, "both players use the host's input delay");

  host.send(new Uint8Array([1, 2, 3]));
  guest.send(new Uint8Array([4, 5]));
  const receive = async (relay: Relay) => {
    for (let i = 0; i < 100; i++) {
      const packet = relay.receive();
      if (packet) return packet;
      await new Promise((r) => setTimeout(r, 10));
    }
    throw new Error("no packet arrived");
  };
  assert.deepEqual(await receive(guest), new Uint8Array([1, 2, 3]));
  assert.deepEqual(await receive(host), new Uint8Array([4, 5]));

  // when a player leaves, the other finds out
  guest.close();
  await assert.rejects(async () => {
    for (let i = 0; i < 100; i++) {
      host.receive();
      await new Promise((r) => setTimeout(r, 10));
    }
  }, /left/);
  host.close();
});

test("players can't join a room for another console", { skip: !url && "no RELAY_URL" }, async () => {
  const host = await Relay.connect({ url: url!, console: "test", game: "1234abcd" });
  await assert.rejects(Relay.connect({ url: url!, console: "nes", room: host.room, game: "1234abcd" }), /another console/);
  await assert.rejects(Relay.connect({ url: url!, console: "test", room: "ZZZZ" }), /no room/);
  host.close();
});
