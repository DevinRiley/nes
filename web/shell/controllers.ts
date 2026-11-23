// The controllers: the keyboard and the first gamepad are controller 1, and
// a second gamepad is controller 2.

import { type PadLayout, readPads } from "./gamepads.js";
import { Keyboard } from "./input.js";

/** The buttons down on controllers 1 and 2 */
export type Buttons = [number, number];

export class Controllers {
  private readonly keyboard: Keyboard;

  constructor(
    keys: Record<string, number>,
    private readonly layout: PadLayout,
  ) {
    this.keyboard = new Keyboard(keys);
  }

  /** Turns the controllers on or off. Off, the keys work as usual, for typing. */
  setActive(active: boolean): void {
    this.keyboard.setActive(active);
  }

  read(): Buttons {
    const [first, second] = readPads(navigator.getGamepads(), this.layout);
    return [this.keyboard.buttons | first, second];
  }
}
