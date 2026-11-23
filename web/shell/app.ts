// The page, for any console: the home screen, where a game's chosen, and the
// game, which Escape quits, back home.

import { AudioOutput } from "./audio.js";
import { bench } from "./bench.js";
import { Controllers } from "./controllers.js";
import type { Console, Emulator } from "./emulator.js";
import { Home } from "./home.js";
import * as netplay from "./netplay.js";
import { Player, type Stats } from "./player.js";
import type { Rom } from "./rom-picker.js";
import { type FrameRunner, LocalRunner } from "./runner.js";
import { SaveStates } from "./save-states.js";
import { GameSave, SaveStore } from "./saves.js";
import { Video } from "./video.js";

/** Runs the page for a console. */
export function run(console: Console): void {
  new App(console).start();
}

class App {
  private readonly params = new URLSearchParams(location.search);
  private readonly status = document.getElementById("status")!;
  private readonly video = new Video(document.getElementById("screen") as HTMLCanvasElement);
  private readonly controllers: Controllers;
  private readonly saves: SaveStore;
  private readonly home: Home;

  private player: Player | undefined;
  private audio: AudioOutput | undefined;
  /** Waiting for a netplay game to start, which Escape cancels */
  private waiting: AbortController | undefined;
  private showStats = false;
  /** Save states, when playing alone: netplay games have to stay the same for both players */
  private states: SaveStates | undefined;
  /** A message to show for a little while, and until when */
  private notice = { text: "", until: 0 };

  constructor(private readonly console: Console) {
    this.controllers = new Controllers(console.keys, console.pad);
    this.saves = new SaveStore(console.id);
    this.home = new Home(console, {
      play: (rom) => void this.play(rom),
      host: (rom) =>
        void this.startNetplay(rom.name, (signal) =>
          netplay.host(console, rom.data, this.inputDelay, (room) => this.home.showStatus(`Room ${room}: waiting for player 2 to join. Escape cancels.`), signal),
        ),
      join: (room, rom) =>
        void this.startNetplay(`Room ${room}`, (signal) =>
          netplay.join(console, room, rom?.data, () => this.home.showStatus("Waiting for the game to start. Escape cancels."), signal),
        ),
    });
  }

  start(): void {
    document.title = this.console.name;
    window.addEventListener("keydown", (event) => this.keyDown(event));
    window.addEventListener("pointerdown", () => this.audio?.resume());
    window.addEventListener("gamepadconnected", () => this.showNotice("Gamepad connected"));
    window.addEventListener("gamepaddisconnected", () => this.showNotice("Gamepad disconnected"));

    // store the save when the page is hidden or closed
    document.addEventListener("visibilitychange", () => {
      if (document.visibilityState === "hidden") {
        this.player?.storeSave();
      }
    });
    window.addEventListener("pagehide", () => this.player?.storeSave());

    // a ROM can also be played from a URL, as ?rom=game.sfc, for testing
    const url = this.params.get("rom");
    if (url) {
      void this.playUrl(url);
    }
  }

  /** Frames of netplay input delay when hosting, ?delay=N, which gives the other player's input time to arrive: 3, or 0 to 8 */
  private get inputDelay(): number {
    const delay = this.params.get("delay");
    return delay === null ? 3 : Math.max(0, Math.min(8, Math.round(Number(delay) || 0)));
  }

  /** Plays a game alone, with its save. */
  private async play(rom: Rom): Promise<void> {
    let emulator: Emulator;
    try {
      emulator = await this.console.start(rom.data);
    } catch (err) {
      this.home.show(`Couldn't start ${rom.name}: ${message(err)}`);
      return;
    }

    // ?bench=600 measures the emulator's speed over 600 frames instead
    const frames = Number(this.params.get("bench"));
    if (frames > 0) {
      this.showGame(emulator.title || rom.name);
      const result = bench(emulator, this.video, frames);
      this.status.textContent = `${result.frames} frames, ${result.msPerFrame.toFixed(2)} ms/frame`;
      return;
    }

    // the game's save, if it has one; it can fail, and the game plays
    // without saving
    let save: GameSave | undefined;
    let states: SaveStates | undefined;
    try {
      const key = await this.console.saveKey(emulator, rom.data);
      states = new SaveStates(emulator, this.saves, key);
      save = await GameSave.load(emulator, key, this.saves);
    } catch (err) {
      globalThis.console.warn("Playing without saving:", err);
    }
    await this.startPlayer(rom.name, emulator, new LocalRunner(emulator), save);
    this.states = states;
  }

  private async playUrl(url: string): Promise<void> {
    try {
      const response = await fetch(url);
      if (!response.ok) {
        throw new Error(`${response.status} ${response.statusText}`);
      }
      await this.play({ name: url, data: new Uint8Array(await response.arrayBuffer()) });
    } catch (err) {
      this.home.show(`Couldn't load ${url}: ${message(err)}`);
    }
  }

  /** Starts a netplay game, once both players are in, or goes back home with why it didn't. */
  private async startNetplay(name: string, connect: (signal: AbortSignal) => Promise<netplay.NetplayGame>): Promise<void> {
    const waiting = new AbortController();
    this.waiting = waiting;
    this.home.showStatus("Connecting...");
    try {
      const game = await connect(waiting.signal);
      await this.startPlayer(name, game.emulator, game.runner, undefined);
    } catch (err) {
      // quitting has already gone home
      if (!waiting.signal.aborted) {
        this.home.show(message(err));
      }
    } finally {
      if (this.waiting === waiting) {
        this.waiting = undefined;
      }
    }
  }

  private async startPlayer(name: string, emulator: Emulator, runner: FrameRunner, save: GameSave | undefined): Promise<void> {
    // one sound output for every game; it can fail, and the game plays
    // without sound
    this.audio ??= await AudioOutput.start(emulator.sampleRate).catch((err) => {
      globalThis.console.warn("Playing without sound:", err);
      return undefined;
    });
    this.audio?.resume();

    this.showGame(emulator.title || name);
    this.player = new Player(emulator, runner, this.video, this.controllers, {
      frameRate: this.console.frameRate,
      audio: this.audio,
      save,
      onStats: (stats) => this.reportStats(stats),
    });
    this.player.start();
  }

  /** Saves or loads the state, and says so. */
  private async useState(action: (states: SaveStates) => Promise<string>): Promise<void> {
    const states = this.states;
    let text = "Save states are off in netplay";
    if (states) {
      text = await action(states).catch((err) => `Couldn't do that: ${message(err)}`);
    }
    this.showNotice(text);
  }

  /** Shows a message over the game for a little while, or on the home screen. */
  private showNotice(text: string): void {
    this.notice = { text, until: performance.now() + 2000 };
    if (this.player) {
      this.status.textContent = text;
    } else if (!this.waiting) {
      this.home.showStatus(text);
    }
  }

  private reportStats(stats: Stats): void {
    const notice = performance.now() < this.notice.until ? this.notice.text : "";
    const speed = this.showStats ? [`${stats.fps.toFixed(0)} fps`, `${stats.msPerFrame.toFixed(1)} ms/frame`, stats.status] : [];
    this.status.textContent = [stats.stopped, notice, ...speed].filter(Boolean).join(" · ");
  }

  private showGame(title: string): void {
    document.title = title;
    this.status.textContent = "";
    this.controllers.setActive(true);
    document.body.classList.add("playing");
  }

  /** Ends the game, or stops waiting for one, and goes back home. */
  private quit(): void {
    this.player?.stop();
    this.player = undefined;
    this.states = undefined;
    this.notice.until = 0;
    this.waiting?.abort();
    this.controllers.setActive(false);
    document.title = this.console.name;
    document.body.classList.remove("playing");
    this.home.show();
  }

  private keyDown(event: KeyboardEvent): void {
    // browsers only start sound after a click or key press
    this.audio?.resume();
    if (event.code === "Escape" && (this.player || this.waiting)) {
      event.preventDefault();
      this.quit();
    } else if (event.code === "F5" && this.player) {
      // rather than reloading the page
      event.preventDefault();
      void this.useState((states) => states.save());
    } else if (event.code === "F9" && this.player) {
      event.preventDefault();
      void this.useState((states) => states.load(() => this.states === states));
    } else if (event.code === "F3" && this.player) {
      event.preventDefault();
      this.showStats = !this.showStats;
      this.status.textContent = "";
    }
  }
}

function message(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}
