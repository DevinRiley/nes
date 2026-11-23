// Decides how many of the emulator's frames to run on each of the screen's.
// The SNES runs at about 60.1 frames a second, and screens refresh at 60Hz,
// 120Hz, or more, so it's usually 1, sometimes 0, and sometimes 2.
//
// With sound playing, the sound card's clock decides: frames run to keep a
// little sound queued, so it never runs out or falls behind. Without sound,
// they run at the SNES's rate, by the clock.

/** The SNES's frame rate: its master clock, over 1364 clocks a line and 262 lines */
export const FRAME_RATE = 21_477_272 / (1364 * 262);

/** The most frames to run at once, catching up. After a longer stall, the rest are skipped. */
const MOST_AT_ONCE = 4;

/** How much sound to keep queued, in seconds */
const QUEUED = 0.05;

/** What the clock needs from the sound */
export interface Sound {
  readonly running: boolean;
  /** Seconds of sound queued */
  readonly queued: number;
}

export class FrameClock {
  /** The time of the last screen frame, in milliseconds, and the frames owed since */
  private last: number | undefined;
  private owed = 0;

  constructor(private readonly sound?: Sound) {}

  /** How many frames to run now, at a screen frame's time, in milliseconds. */
  due(now: number): number {
    const elapsed = this.last === undefined ? 0 : now - this.last;
    this.last = now;

    if (this.sound?.running) {
      this.owed = 0;
      const short = QUEUED - this.sound.queued;
      return Math.min(MOST_AT_ONCE, Math.max(0, Math.ceil(short * FRAME_RATE)));
    }

    this.owed += (elapsed / 1000) * FRAME_RATE;
    let frames = Math.floor(this.owed);
    this.owed -= frames;
    if (frames > MOST_AT_ONCE) {
      frames = MOST_AT_ONCE;
      this.owed = 0;
    }
    return frames;
  }
}
