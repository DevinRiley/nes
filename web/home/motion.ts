// How a controller moves: it faces the viewer, still, until it's being
// chosen, when it grows, and leans toward the pointer. It can also be grabbed
// and turned all the way around, until it's let go, when it keeps spinning
// for a moment, then comes back to face the viewer.

import { Quaternion, Vector3 } from "three";

/** How far it leans, either way, in radians */
const LEAN = 0.4;
/** How quickly it eases to where it's going, per second */
const EASE = 7;
/** How quickly its spin slows down, per second */
const FRICTION = 2.5;
/** The fastest it spins when it's let go, in radians a second */
const FASTEST = 14;
/** The spin, in radians a second, below which it starts coming back */
const SLOW = 3;
/** How quickly it comes back, per second */
const RETURN = 5;

const FACING = new Quaternion();

export interface Pose {
  /** Which way it's facing */
  rotation: Quaternion;
  scale: number;
}

export class Motion {
  readonly pose: Pose = { rotation: new Quaternion(), scale: 1 };
  /** Whether it's being chosen: pointed at, or focused */
  chosen = false;
  /** Where the pointer is, from -1 to 1, from the top left */
  pointer = { x: 0, y: 0 };

  /** How far it's leaning, around y and x, in radians */
  private readonly lean = { yaw: 0, pitch: 0 };
  /** How far it's been turned, by being grabbed */
  private readonly turned = new Quaternion();
  /** How fast it's spinning, around each axis, in radians a second */
  private readonly spin = new Vector3();
  private grabbed = false;

  /** When still, for people who'd rather pages didn't move, it only moves when it's grabbed, and changes at once. */
  constructor(private readonly still: boolean) {}

  grab(): void {
    this.grabbed = true;
    this.spin.set(0, 0, 0);
  }

  /** Turns it, around the screen's y and x axes, in radians. */
  turn(yaw: number, pitch: number): void {
    rotate(this.turned, new Vector3(pitch, yaw, 0));
  }

  /** Lets it go, spinning at a speed around y and x, in radians a second. */
  release(yaw: number, pitch: number): void {
    this.grabbed = false;
    this.spin.set(pitch, yaw, 0).clampLength(0, FASTEST);
  }

  update(seconds: number): void {
    const { pose, lean, turned } = this;
    const ease = this.still ? 1 : easing(EASE, seconds);
    const reach = this.chosen && !this.grabbed && !this.still ? LEAN : 0;
    lean.yaw += (this.pointer.x * reach - lean.yaw) * ease;
    lean.pitch += (this.pointer.y * reach - lean.pitch) * ease;
    pose.scale += ((this.chosen || this.grabbed ? 1.12 : 1) - pose.scale) * ease;

    if (!this.grabbed) {
      this.comeBack(seconds);
    }
    pose.rotation.copy(turned);
    rotate(pose.rotation, new Vector3(lean.pitch, 0, 0));
    pose.rotation.multiply(new Quaternion().setFromAxisAngle(new Vector3(0, 1, 0), lean.yaw));
  }

  /** Spins, slowing down, and as it does, turns back to face the viewer, the shortest way. */
  private comeBack(seconds: number): void {
    if (this.still) {
      this.turned.copy(FACING);
      return;
    }
    rotate(this.turned, this.spin.clone().multiplyScalar(seconds));
    this.spin.multiplyScalar(1 - easing(FRICTION, seconds));
    const slowed = 1 - Math.min(this.spin.length() / SLOW, 1);
    this.turned.slerp(FACING, easing(RETURN * slowed, seconds));
  }
}

/** How much of the way to go, easing at a rate per second. */
function easing(rate: number, seconds: number): number {
  return 1 - Math.exp(-rate * seconds);
}

/** Rotates by a vector: around its direction, by its length in radians, whichever way the rotation already is. */
function rotate(rotation: Quaternion, by: Vector3): void {
  const angle = by.length();
  if (angle > 0) {
    rotation.premultiply(new Quaternion().setFromAxisAngle(by.clone().divideScalar(angle), angle)).normalize();
  }
}
