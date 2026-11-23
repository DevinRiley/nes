// How the player runs frames: on its own, or in a netplay game, where the
// session decides, and can roll back, wait, or skip.

import type { Emulator } from "./emulator.js";

export interface FrameRunner {
  /** Runs the next frame with the local player's buttons, returning whether one ran. */
  run(buttons: number): boolean;
  /** What to show about how the game's going, if anything */
  status(): string;
  /** Ends the game. */
  close(): void;
}

/** Runs frames with the keyboard as controller 1. */
export class LocalRunner implements FrameRunner {
  constructor(private readonly emulator: Emulator) {}

  run(buttons: number): boolean {
    this.emulator.setButtons(1, buttons);
    this.emulator.runFrame();
    return true;
  }

  status(): string {
    return "";
  }

  close(): void {}
}
