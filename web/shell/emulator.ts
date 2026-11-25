// What the shell needs from each console's emulator. The shell doesn't know
// which console it's running: web/nes and web/snes describe theirs.

import type { GameDatabase } from "./game-names.js";
import type { PadLayout } from "./gamepads.js";

/** A frame's picture, as RGBA, a line at a time. */
export interface Picture {
  pixels: Uint8ClampedArray;
  width: number;
  height: number;
}

/** A game being emulated. */
export interface Emulator {
  /** The game's title, from its ROM, or "" if it doesn't have one */
  readonly title: string;
  /** Identifies the game, the same for everyone playing it */
  readonly gameId: string;
  /** The rate of the sound the emulator makes, in samples per second */
  readonly sampleRate: number;

  /** Sets which buttons are down on controller 1 or 2, as the console's button bits ORed together. */
  setButtons(controller: 1 | 2, buttons: number): void;
  runFrame(): void;
  /** Runs a frame without drawing it or keeping its sound, for netplay's rollbacks. */
  runFrameHeadless(): void;
  /** The last frame's picture, which is only good until the next frame runs. */
  picture(): Picture;
  /** The sound made since the last call: stereo 16-bit samples, left then right. */
  takeAudio(): Int16Array;

  /** A copy of the game's save, the cartridge's battery backed RAM: empty for games without one. */
  saveRam(): Uint8Array;
  /** Loads the game's save, before running any frames. */
  loadSaveRam(data: Uint8Array): void;

  /** Saves the state in a slot, from 0 to 15, and loads it, for netplay's rollbacks. */
  saveState(slot: number): void;
  loadState(slot: number): void;
  /** A checksum of the state saved in a slot, to compare with the other player's. */
  checksum(slot: number): number;

  /** The whole state as bytes, to keep between sessions, and loading it, if the console can. Loading throws if it's another game's, or from an incompatible version. */
  exportState?(): Uint8Array;
  importState?(data: Uint8Array): void;

  /** Frees the emulator, which can't be used after. */
  close(): void;
}

/** A console the shell can run games for. */
export interface Console {
  /** Which console it is to the netplay relay, e.g. "snes" */
  readonly id: string;
  readonly name: string;
  /** Its ROM files' extensions, e.g. ".sfc" */
  readonly extensions: string[];
  /** The button each key is, by the key's code, which is where it is on the keyboard, not its label */
  readonly keys: Record<string, number>;
  /** The button each of a gamepad's is */
  readonly pad: PadLayout;
  readonly keyHelp: string;
  /** How many bytes a controller's buttons take, in netplay */
  readonly inputBytes: 1 | 2;
  /** Where its games are named, and their boxes' pictures found */
  readonly database: GameDatabase;
  /** Frames a second */
  readonly frameRate: number;

  /** Starts a game, failing if the ROM isn't one for this console. */
  start(rom: Uint8Array): Promise<Emulator>;
  /** The key a game's save is kept by in the browser. */
  saveKey(emulator: Emulator, rom: Uint8Array): Promise<string>;
}
