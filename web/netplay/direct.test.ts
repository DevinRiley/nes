// WebRTC isn't in Node, so this checks what happens without it: the
// packets go through the link. Connecting directly is tested in a browser.

import assert from "node:assert/strict";
import { test } from "node:test";
import { DirectTransport, type Link } from "./direct.js";

class FakeLink implements Link {
  sent: Uint8Array[] = [];
  arriving: Uint8Array[] = [];
  closed = false;
  post(packet: Uint8Array): void {
    this.sent.push(packet);
  }
  send(packet: Uint8Array): void {
    this.sent.push(packet);
  }
  receive(): Uint8Array | undefined {
    return this.arriving.shift();
  }
  close(): void {
    this.closed = true;
  }
}

test("without WebRTC, packets go through the link, and signals are left out", () => {
  const link = new FakeLink();
  const transport = new DirectTransport(link, 0, {});
  assert.equal(transport.direct, false);
  transport.send(new Uint8Array([1, 2, 3]));
  assert.deepEqual(link.sent, [new Uint8Array([1, 2, 3])]);

  const signal = new Uint8Array([..."W{}"].map((c) => c.charCodeAt(0)));
  link.arriving.push(signal, new Uint8Array([2, 9]), signal);
  assert.deepEqual(transport.receive(), new Uint8Array([2, 9]));
  assert.equal(transport.receive(), undefined);
  transport.close();
  assert.ok(link.closed);
});
