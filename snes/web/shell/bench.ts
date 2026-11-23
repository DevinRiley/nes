// Measures how fast the emulator runs in this browser: runs some frames as
// fast as it can, without sound or waiting for the screen, and shows the
// last one.

import type { Emulator } from "./emulator.js";
import type { Video } from "./video.js";

export interface BenchResult {
  frames: number;
  msPerFrame: number;
}

export function bench(emulator: Emulator, video: Video, frames: number): BenchResult {
  const start = performance.now();
  for (let i = 0; i < frames; i++) {
    emulator.runFrame();
    emulator.takeAudio();
  }
  const elapsed = performance.now() - start;
  video.draw(emulator.picture());
  return { frames, msPerFrame: elapsed / frames };
}
