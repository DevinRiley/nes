// Plays a game: runs its frames as the clock says, with the
// controllers' buttons, on its own or through netplay, as its FrameRunner does, shows
// and plays the picture and sound it makes, and keeps its save.

import type { AudioOutput } from "./audio.js";
import { FrameClock } from "./clock.js";
import type { Controllers } from "./controllers.js";
import type { Emulator } from "./emulator.js";
import type { FrameRunner } from "./runner.js";
import type { GameSave } from "./saves.js";
import type { Video } from "./video.js";

/** How the player's keeping up, over the last second */
export interface Stats {
  /** Emulator frames run a second */
  fps: number;
  /** How long running a frame takes, including netplay's rollbacks, in milliseconds */
  msPerFrame: number;
  /** What the runner says about the game, like how netplay's going */
  status: string;
  /** Why the game stopped, if it has */
  stopped: string;
}

export interface PlayerOptions {
  /** The console's frames a second */
  frameRate: number;
  /** Where the sound goes; without it, the game's silent */
  audio?: AudioOutput;
  /** The game's save, if it keeps one */
  save?: GameSave;
  onStats?: (stats: Stats) => void;
}

export class Player {
  private readonly clock: FrameClock;
  private animationFrame: number | undefined;

  private framesRun = 0;
  private running = 0;
  private statsSince = performance.now();

  constructor(
    private readonly emulator: Emulator,
    private readonly runner: FrameRunner,
    private readonly video: Video,
    private readonly controllers: Controllers,
    private readonly options: PlayerOptions,
  ) {
    this.clock = new FrameClock(options.frameRate, options.audio);
  }

  start(): void {
    if (this.animationFrame === undefined) {
      this.animationFrame = requestAnimationFrame(this.tick);
    }
  }

  /** Stops the game for good, storing its save, and leaving netplay. */
  stop(): void {
    if (this.animationFrame !== undefined) {
      cancelAnimationFrame(this.animationFrame);
      this.animationFrame = undefined;
    }
    this.storeSave();
    this.runner.close();
    this.emulator.close();
  }

  /** Stores the game's save, if it's changed, as when the page is closed. */
  storeSave(): void {
    this.options.save?.storeIfChanged();
  }

  private readonly tick = (now: number) => {
    this.animationFrame = requestAnimationFrame(this.tick);

    let ran = false;
    for (let due = this.clock.due(now); due > 0; due--) {
      ran = this.runFrame() || ran;
    }
    if (ran) {
      this.video.draw(this.emulator.picture());
    }
    this.reportStats(now);
  };

  /** Runs a frame, returning whether one ran, as netplay can wait. */
  private runFrame(): boolean {
    const start = performance.now();
    const ran = this.runner.run(this.controllers.read());
    if (!ran) {
      return false;
    }
    this.running += performance.now() - start;
    this.framesRun++;
    this.options.save?.frameRan();

    // the sound is taken every frame, so it doesn't pile up, but only
    // played once the browser lets it start
    const samples = this.emulator.takeAudio();
    if (this.options.audio?.running) {
      this.options.audio.play(samples);
    }
    return true;
  }

  private reportStats(now: number): void {
    const elapsed = now - this.statsSince;
    if (elapsed < 1000) {
      return;
    }
    this.options.onStats?.({
      fps: (this.framesRun * 1000) / elapsed,
      msPerFrame: this.framesRun ? this.running / this.framesRun : 0,
      status: this.runner.status(),
      stopped: this.runner.stopped(),
    });
    this.framesRun = 0;
    this.running = 0;
    this.statsSince = now;
  }
}
