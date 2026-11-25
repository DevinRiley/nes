// The NES, emulated by the Go package, built into WebAssembly by cmd/web,
// which defines newNES.

import type { Console, Emulator, Picture } from "../shell/emulator.js";
import { PadButton } from "../shell/gamepads.js";

/** What newNES returns (cmd/web/emulator.go). Functions that can fail return why. */
interface GoEmulator {
  gameId: string;
  sampleRate: number;
  width: number;
  height: number;
  setButtons(controller: 1 | 2, buttons: number): void;
  runFrame(headless: boolean): void;
  picture(into: Uint8Array): void;
  takeAudio(): Uint8Array;
  saveRam(): Uint8Array;
  loadSaveRam(data: Uint8Array): string | null | undefined;
  saveState(slot: number): void;
  loadState(slot: number): void;
  checksum(slot: number): number;
  exportState(): Uint8Array | string;
  importState(data: Uint8Array): string | null | undefined;
  close(): void;
}

/** Go's support for running in a page, from wasm_exec.js, which comes with Go. */
declare class Go {
  importObject: WebAssembly.Imports;
  run(instance: WebAssembly.Instance): Promise<void>;
}

declare global {
  var newNES: ((rom: Uint8Array) => GoEmulator | { error: string }) | undefined;
}

let loading: Promise<void> | undefined;

/** Loads the WebAssembly module, once. */
function load(): Promise<void> {
  loading ??= (async () => {
    // a variable, so the bundler leaves loading it to the page
    const support = new URL("./wasm_exec.js", import.meta.url).href;
    await import(support);
    const go = new Go();
    const { instance } = await WebAssembly.instantiateStreaming(fetch(new URL("./nes.wasm", import.meta.url)), go.importObject);
    // it keeps running, and has defined newNES by the time this returns
    void go.run(instance);
  })();
  return loading;
}

class NesEmulator implements Emulator {
  readonly title = "";
  private readonly pixels: Uint8ClampedArray;

  constructor(private readonly go: GoEmulator) {
    this.pixels = new Uint8ClampedArray(go.width * go.height * 4);
  }

  get gameId(): string {
    return this.go.gameId;
  }
  get sampleRate(): number {
    return this.go.sampleRate;
  }
  setButtons(controller: 1 | 2, buttons: number): void {
    this.go.setButtons(controller, buttons);
  }
  runFrame(): void {
    this.go.runFrame(false);
  }
  runFrameHeadless(): void {
    this.go.runFrame(true);
  }
  picture(): Picture {
    this.go.picture(new Uint8Array(this.pixels.buffer));
    return { pixels: this.pixels, width: this.go.width, height: this.go.height };
  }
  takeAudio(): Int16Array {
    const bytes = this.go.takeAudio();
    return new Int16Array(bytes.buffer, 0, bytes.length / 2);
  }
  saveRam(): Uint8Array {
    return this.go.saveRam();
  }
  loadSaveRam(data: Uint8Array): void {
    const error = this.go.loadSaveRam(data);
    if (error) {
      throw new Error(error);
    }
  }
  saveState(slot: number): void {
    this.go.saveState(slot);
  }
  loadState(slot: number): void {
    this.go.loadState(slot);
  }
  checksum(slot: number): number {
    return this.go.checksum(slot);
  }
  exportState(): Uint8Array {
    const state = this.go.exportState();
    if (typeof state === "string") {
      throw new Error(state);
    }
    return state;
  }
  importState(data: Uint8Array): void {
    const error = this.go.importState(data);
    if (error) {
      throw new Error(error);
    }
  }
  close(): void {
    this.go.close();
  }
}

/** The controller's buttons, as controller.go numbers them */
const Button = { A: 0x01, B: 0x02, Select: 0x04, Start: 0x08, Up: 0x10, Down: 0x20, Left: 0x40, Right: 0x80 };

export const nes: Console = {
  id: "nes",
  name: "NES",
  extensions: [".nes"],
  keys: {
    ArrowUp: Button.Up,
    ArrowDown: Button.Down,
    ArrowLeft: Button.Left,
    ArrowRight: Button.Right,
    KeyX: Button.A,
    KeyZ: Button.B,
    Enter: Button.Start,
    ShiftRight: Button.Select,
  },
  // A and B are each 2 buttons, so either pair next to each other works
  pad: {
    [PadButton.Bottom]: Button.B,
    [PadButton.Left]: Button.B,
    [PadButton.Right]: Button.A,
    [PadButton.Top]: Button.A,
    [PadButton.Select]: Button.Select,
    [PadButton.Start]: Button.Start,
    [PadButton.Up]: Button.Up,
    [PadButton.Down]: Button.Down,
    [PadButton.PadLeft]: Button.Left,
    [PadButton.PadRight]: Button.Right,
  },
  database: {
    system: "Nintendo - Nintendo Entertainment System",
    // the iNES header, and the trainer after it, if there is one
    headerless(rom) {
      if (rom[0] !== 0x4e || rom[1] !== 0x45 || rom[2] !== 0x53 || rom[3] !== 0x1a) {
        return rom;
      }
      return rom.subarray(rom[6] & 0x04 ? 16 + 512 : 16);
    },
  },
  keyHelp: "Arrows to move, X is A, Z is B, Enter is Start, right Shift is Select, or use a gamepad, F5 saves the state and F9 loads it",
  inputBytes: 1,
  // the CPU's clock, over 29780.5 cycles a frame
  frameRate: 1_789_773 / 29780.5,

  async start(rom) {
    await load();
    const emulator = globalThis.newNES!(rom);
    if ("error" in emulator) {
      throw new Error(emulator.error);
    }
    return new NesEmulator(emulator);
  },

  saveKey: async (emulator) => emulator.gameId,
};
