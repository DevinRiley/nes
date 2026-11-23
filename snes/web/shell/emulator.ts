// The emulator, built into WebAssembly from the Rust crate in ../src. This
// wraps what wasm-bindgen generates, so the rest of the shell doesn't deal
// with loading the module or reading its memory.

import init, { Button, Emulator as WasmEmulator, sampleRate } from "../pkg/snes_web.js";

export { Button };

/** A frame's picture, as RGBA, a line at a time. */
export interface Picture {
  pixels: Uint8ClampedArray;
  width: number;
  height: number;
}

let memory: WebAssembly.Memory | undefined;

/** Loads the WebAssembly module, once. */
async function load(): Promise<WebAssembly.Memory> {
  if (!memory) {
    memory = (await init()).memory;
  }
  return memory;
}

export class Emulator {
  private constructor(
    private readonly wasm: WasmEmulator,
    private readonly memory: WebAssembly.Memory,
  ) {}

  /** Starts a game, failing if the ROM isn't an SNES game. */
  static async start(rom: Uint8Array): Promise<Emulator> {
    const memory = await load();
    return new Emulator(new WasmEmulator(rom), memory);
  }

  /** The rate of the sound the emulator makes, in samples per second */
  get sampleRate(): number {
    return sampleRate();
  }

  get title(): string {
    return this.wasm.title;
  }

  /** Sets which buttons are down on controller 1 or 2, as Buttons ORed together. */
  setButtons(controller: 1 | 2, buttons: number): void {
    this.wasm.setButtons(controller, buttons);
  }

  runFrame(): void {
    this.wasm.runFrame();
  }

  /** Runs a frame without drawing it or keeping its sound, for netplay's rollbacks. */
  runFrameHeadless(): void {
    this.wasm.runFrameHeadless();
  }

  /** Saves the state in a slot, from 0 to 15, and loads it, for netplay's rollbacks. */
  saveState(slot: number): void {
    this.wasm.saveState(slot);
  }

  loadState(slot: number): void {
    this.wasm.loadState(slot);
  }

  /** A checksum of the state saved in a slot, to compare with the other player's. */
  checksum(slot: number): number {
    return this.wasm.checksum(slot);
  }

  /**
   * The last frame's picture. It's a view of the module's memory, so it's
   * only good until the next frame runs.
   */
  picture(): Picture {
    const { width, height } = this.wasm;
    // the view is made each time, as the memory's buffer changes if it grows
    const pixels = new Uint8ClampedArray(this.memory.buffer, this.wasm.pixels, width * height * 4);
    return { pixels, width, height };
  }

  /** A copy of the game's save, the cartridge's battery backed RAM: empty for games without one. */
  saveRam(): Uint8Array {
    return this.wasm.saveRam();
  }

  /** Loads the game's save, before running any frames. */
  loadSaveRam(data: Uint8Array): void {
    this.wasm.loadSaveRam(data);
  }

  /** The sound made since the last call: stereo 16-bit samples, left then right. */
  takeAudio(): Int16Array {
    return this.wasm.takeAudio();
  }
}
