// The keyboard, as a controller. Keys are matched by where they are, not
// what they're labeled, so the layout works with any keyboard language.

import { Button } from "./emulator.js";

/** The same layout as the desktop player's */
const KEYS: Record<string, Button> = {
  ArrowUp: Button.Up,
  ArrowDown: Button.Down,
  ArrowLeft: Button.Left,
  ArrowRight: Button.Right,
  KeyX: Button.A,
  KeyZ: Button.B,
  KeyS: Button.X,
  KeyA: Button.Y,
  KeyQ: Button.L,
  KeyW: Button.R,
  Enter: Button.Start,
  ShiftRight: Button.Select,
};

export class Keyboard {
  private pressed = 0;
  private readonly listener = (event: KeyboardEvent) => this.handle(event);

  constructor(private readonly target: Window = window) {
    target.addEventListener("keydown", this.listener);
    target.addEventListener("keyup", this.listener);
    // keys let go of while the page wasn't focused would stay down
    target.addEventListener("blur", this.release);
  }

  /** The buttons down, as Buttons ORed together. */
  get buttons(): number {
    return this.pressed;
  }

  dispose(): void {
    this.target.removeEventListener("keydown", this.listener);
    this.target.removeEventListener("keyup", this.listener);
    this.target.removeEventListener("blur", this.release);
  }

  private handle(event: KeyboardEvent): void {
    const button = KEYS[event.code];
    if (button === undefined) {
      return;
    }
    // keep the arrow keys from scrolling the page
    event.preventDefault();
    if (event.type === "keydown") {
      this.pressed |= button;
    } else {
      this.pressed &= ~button;
    }
  }

  private readonly release = () => {
    this.pressed = 0;
  };
}
