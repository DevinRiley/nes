// How the player runs frames: on its own, or in a netplay game, where the
// session decides, and can roll back, wait, or skip.

import type { Buttons } from "./controllers.js";
import type { Emulator } from "./emulator.js";

export interface FrameRunner {
  /** Runs the next frame with the buttons down on this computer's controllers, returning whether one ran. */
  run(buttons: Buttons): boolean;
  /** What to show about how the game's going, with the speed, if anything */
  status(): string;
  /** Why the game stopped, if it has, which is always shown */
  stopped(): string;
  /** Ends the game. */
  close(): void;
}

/** Runs frames for one or two players on this computer. */
export class LocalRunner implements FrameRunner {
  constructor(private readonly emulator: Emulator) {}

  run(buttons: Buttons): boolean {
    this.emulator.setButtons(1, buttons[0]);
    this.emulator.setButtons(2, buttons[1]);
    this.emulator.runFrame();
    return true;
  }

  status(): string {
    return "";
  }

  stopped(): string {
    return "";
  }

  close(): void {}
}
