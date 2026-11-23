// The keyboard, as a controller. Keys are matched by where they are, not
// what they're labeled, so the layout works with any keyboard language.

export class Keyboard {
  private pressed = 0;
  private active = false;

  constructor(
    /** The button each key is, by its code */
    private readonly keys: Record<string, number>,
    target: Window = window,
  ) {
    target.addEventListener("keydown", (event) => this.handle(event, true));
    target.addEventListener("keyup", (event) => this.handle(event, false));
    // keys let go of while the page wasn't focused would stay down
    target.addEventListener("blur", () => (this.pressed = 0));
  }

  /** The buttons down, as button bits ORed together. */
  get buttons(): number {
    return this.pressed;
  }

  /** Turns the controller on or off. Off, the keys work as usual, for typing. */
  setActive(active: boolean): void {
    this.active = active;
    this.pressed = 0;
  }

  private handle(event: KeyboardEvent, down: boolean): void {
    const button = this.keys[event.code];
    if (button === undefined || !this.active) {
      return;
    }
    // keep the arrow keys from scrolling the page
    event.preventDefault();
    this.pressed = down ? this.pressed | button : this.pressed & ~button;
  }
}
