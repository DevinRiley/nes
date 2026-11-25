// The SNES, emulated by the Rust crate in snes/, built into WebAssembly with
// wasm-bindgen by snes/web. The picture is read from the module's memory,
// without a copy.

import init, { Button, Emulator as WasmEmulator, sampleRate } from "../../snes/web/pkg/snes_web.js";
import { gameId } from "../netplay/relay.js";
import type { Console, Emulator, Picture } from "../shell/emulator.js";
import { PadButton } from "../shell/gamepads.js";

let memory: WebAssembly.Memory | undefined;

class SnesEmulator implements Emulator {
  readonly sampleRate = sampleRate();
  readonly gameId: string;

  constructor(
    private readonly wasm: WasmEmulator,
    private readonly memory: WebAssembly.Memory,
    rom: Uint8Array,
  ) {
    this.gameId = gameId(rom);
  }

  get title(): string {
    return this.wasm.title;
  }
  setButtons(controller: 1 | 2, buttons: number): void {
    this.wasm.setButtons(controller, buttons);
  }
  runFrame(): void {
    this.wasm.runFrame();
  }
  runFrameHeadless(): void {
    this.wasm.runFrameHeadless();
  }
  picture(): Picture {
    const { width, height } = this.wasm;
    // the view is made each time, as the memory's buffer changes if it grows
    return { pixels: new Uint8ClampedArray(this.memory.buffer, this.wasm.pixels, width * height * 4), width, height };
  }
  takeAudio(): Int16Array {
    return this.wasm.takeAudio();
  }
  saveRam(): Uint8Array {
    return this.wasm.saveRam();
  }
  loadSaveRam(data: Uint8Array): void {
    this.wasm.loadSaveRam(data);
  }
  saveState(slot: number): void {
    this.wasm.saveState(slot);
  }
  loadState(slot: number): void {
    this.wasm.loadState(slot);
  }
  checksum(slot: number): number {
    return this.wasm.checksum(slot);
  }
  close(): void {
    this.wasm.free();
  }
}

export const snes: Console = {
  id: "snes",
  name: "Super Nintendo",
  extensions: [".sfc", ".smc"],
  keys: {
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
  },
  pad: {
    [PadButton.Bottom]: Button.B,
    [PadButton.Right]: Button.A,
    [PadButton.Left]: Button.Y,
    [PadButton.Top]: Button.X,
    [PadButton.ShoulderLeft]: Button.L,
    [PadButton.ShoulderRight]: Button.R,
    [PadButton.Select]: Button.Select,
    [PadButton.Start]: Button.Start,
    [PadButton.Up]: Button.Up,
    [PadButton.Down]: Button.Down,
    [PadButton.PadLeft]: Button.Left,
    [PadButton.PadRight]: Button.Right,
  },
  database: {
    system: "Nintendo - Super Nintendo Entertainment System",
    // the header copiers added, which makes the size 512 bytes over a whole number of kilobytes
    headerless: (rom) => (rom.length % 1024 === 512 ? rom.subarray(512) : rom),
  },
  keyHelp: "Arrows to move, X is A, Z is B, S is X, A is Y, Q and W are L and R, Enter is Start, right Shift is Select, or use a gamepad",
  inputBytes: 2,
  // the master clock, over 1364 clocks a line and 262 lines
  frameRate: 21_477_272 / (1364 * 262),

  async start(rom) {
    memory ??= (await init()).memory;
    return new SnesEmulator(new WasmEmulator(rom), memory, rom);
  },

  /** A hex SHA-256 of the ROM */
  async saveKey(_emulator, rom) {
    // sliced, as hashing takes bytes in an ArrayBuffer of their own
    const digest = new Uint8Array(await crypto.subtle.digest("SHA-256", rom.slice()));
    return Array.from(digest, (byte) => byte.toString(16).padStart(2, "0")).join("");
  },
};
