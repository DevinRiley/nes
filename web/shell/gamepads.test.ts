import assert from "node:assert/strict";
import { test } from "node:test";
import { PadButton, type PadState, padButtons, readPads } from "./gamepads.js";

const layout = { [PadButton.Bottom]: 1, [PadButton.Right]: 2, [PadButton.Up]: 4, [PadButton.Down]: 8, [PadButton.PadLeft]: 16, [PadButton.PadRight]: 32 };

const pad = (pressed: number[], axes = [0, 0, 0, 0], connected = true): PadState => ({
  connected,
  axes,
  buttons: Array.from({ length: 17 }, (_, i) => ({ pressed: pressed.includes(i) })),
});

test("buttons are read by position, ignoring ones the console doesn't have", () => {
  assert.equal(padButtons(pad([PadButton.Bottom, PadButton.Up, 16]), layout), 1 | 4);
  assert.equal(padButtons(pad([]), layout), 0);
});

test("the left stick is the D-pad, once it's pushed far enough", () => {
  assert.equal(padButtons(pad([], [-0.9, 0.8]), layout), 16 | 8);
  assert.equal(padButtons(pad([], [0.9, -0.8]), layout), 32 | 4);
  assert.equal(padButtons(pad([], [0.2, -0.2, 1, 1]), layout), 0);
});

test("the first two pads connected are the players, wherever they are in the list", () => {
  assert.deepEqual(readPads([null, pad([PadButton.Bottom]), pad([PadButton.Right], [], false), pad([PadButton.Up])], layout), [1, 4]);
  assert.deepEqual(readPads([null, null], layout), [0, 0]);
});
