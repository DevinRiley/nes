import assert from "node:assert/strict";
import { test } from "node:test";
import { Quaternion, Vector3 } from "three";
import { Motion } from "./motion.js";

function run(motion: Motion, seconds: number): void {
  for (let t = 0; t < seconds; t += 1 / 60) {
    motion.update(1 / 60);
  }
}

/** How far it is from facing the viewer, in radians */
const away = (motion: Motion) => motion.pose.rotation.angleTo(new Quaternion());
/** Where its face points */
const face = (motion: Motion) => new Vector3(0, 0, 1).applyQuaternion(motion.pose.rotation);

test("a controller doesn't move until it's chosen", () => {
  const motion = new Motion(false);
  run(motion, 5);
  assert.equal(away(motion), 0);
  assert.equal(motion.pose.scale, 1);
});

test("a chosen controller leans toward the pointer, then goes back", () => {
  const motion = new Motion(false);
  motion.chosen = true;
  motion.pointer = { x: 1, y: -1 }; // the top right
  run(motion, 3);
  assert.ok(face(motion).x > 0.3 && face(motion).y > 0.3 && motion.pose.scale > 1.1);
  motion.chosen = false;
  run(motion, 3);
  assert.ok(away(motion) < 0.001 && motion.pose.scale < 1.001);
});

test("a grabbed controller turns all the way around, and stays until it's let go", () => {
  const motion = new Motion(false);
  motion.grab();
  motion.turn(Math.PI, 0);
  run(motion, 2);
  assert.ok(face(motion).z < -0.99, "it should show its back");
  motion.turn(Math.PI, 0);
  run(motion, 1);
  assert.ok(away(motion) < 0.001, "it should be all the way around");
  motion.turn(0, Math.PI / 2);
  run(motion, 1);
  assert.ok(face(motion).y < -0.99, "pulled down, it should face down");
  motion.release(0, 0);
  run(motion, 3);
  assert.ok(away(motion) < 0.001, "it should come back");
});

test("turning is around the screen's axes, however it's been turned", () => {
  const motion = new Motion(false);
  motion.grab();
  motion.turn(Math.PI, 0);
  motion.turn(0, 0.5);
  motion.update(1 / 60);
  assert.ok(face(motion).y > 0.4);
});

test("a flicked controller spins for a while, then comes back", () => {
  const motion = new Motion(false);
  motion.grab();
  motion.turn(0.5, 0);
  motion.release(10, 0);
  let most = 0;
  for (let t = 0; t < 1; t += 1 / 60) {
    motion.update(1 / 60);
    most = Math.max(most, away(motion));
  }
  assert.ok(most > 3, `it only turned ${most}`);
  run(motion, 4);
  assert.ok(away(motion) < 0.001);
});

test("a controller can stay still, except when it's grabbed", () => {
  const motion = new Motion(true);
  motion.chosen = true;
  motion.pointer = { x: 1, y: 1 };
  run(motion, 1);
  assert.equal(away(motion), 0);
  motion.grab();
  motion.turn(1, 0);
  motion.update(1 / 60);
  assert.ok(away(motion) > 0.99);
  motion.release(10, 0);
  motion.update(1 / 60);
  assert.equal(away(motion), 0);
});
