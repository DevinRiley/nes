// Plays a game: runs the emulator as the clock says, with the keyboard as
// controller 1, shows and plays the picture and sound it makes, and keeps
// its save.

import type { AudioOutput } from "./audio.js";
import { FrameClock } from "./clock.js";
import type { Emulator } from "./emulator.js";
import type { Keyboard } from "./input.js";
import type { GameSave } from "./saves.js";
import type { Video } from "./video.js";

/** How the player's keeping up, over the last second */
export interface Stats {
  /** Emulator frames run a second */
  fps: number;
  /** How long the emulator takes to run a frame, in milliseconds */
  msPerFrame: number;
}

export class Player {
  private readonly clock: FrameClock;
  private animationFrame: number | undefined;

  private framesRun = 0;
  private emulating = 0;
  private statsSince = performance.now();

  constructor(
    private readonly emulator: Emulator,
    private readonly video: Video,
    private readonly keyboard: Keyboard,
    private readonly audio: AudioOutput | undefined,
    private readonly save: GameSave | undefined,
    private readonly onStats: (stats: Stats) => void = () => {},
  ) {
    this.clock = new FrameClock(audio);
  }

  start(): void {
    if (this.animationFrame === undefined) {
      this.animationFrame = requestAnimationFrame(this.tick);
    }
  }

  /** Stops the game, storing its save. */
  stop(): void {
    if (this.animationFrame !== undefined) {
      cancelAnimationFrame(this.animationFrame);
      this.animationFrame = undefined;
    }
    this.storeSave();
  }

  /** Stores the game's save, if it's changed, as when the page is closed. */
  storeSave(): void {
    this.save?.storeIfChanged();
  }

  private readonly tick = (now: number) => {
    this.animationFrame = requestAnimationFrame(this.tick);

    const frames = this.clock.due(now);
    for (let i = 0; i < frames; i++) {
      this.runFrame();
    }
    if (frames > 0) {
      this.video.draw(this.emulator.picture());
    }
    this.reportStats(now);
  };

  private runFrame(): void {
    this.emulator.setButtons(1, this.keyboard.buttons);
    const start = performance.now();
    this.emulator.runFrame();
    this.emulating += performance.now() - start;
    this.framesRun++;
    this.save?.frameRan();

    // the sound is taken every frame, so it doesn't pile up, but only
    // played once the browser lets it start
    const samples = this.emulator.takeAudio();
    if (this.audio?.running) {
      this.audio.play(samples);
    }
  }

  private reportStats(now: number): void {
    const elapsed = now - this.statsSince;
    if (elapsed < 1000) {
      return;
    }
    this.onStats({
      fps: (this.framesRun * 1000) / elapsed,
      msPerFrame: this.framesRun ? this.emulating / this.framesRun : 0,
    });
    this.framesRun = 0;
    this.emulating = 0;
    this.statsSince = now;
  }
}
