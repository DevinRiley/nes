// The page: the home screen, where a game's chosen, and the game, which
// Escape quits, back home.

import { AudioOutput } from "./audio.js";
import { bench } from "./bench.js";
import { Emulator } from "./emulator.js";
import { Home } from "./home.js";
import { Keyboard } from "./input.js";
import * as netplay from "./netplay.js";
import { Player, type Stats } from "./player.js";
import type { Rom } from "./rom-picker.js";
import { type FrameRunner, LocalRunner } from "./runner.js";
import { GameSave, SaveStore } from "./saves.js";
import { Video } from "./video.js";

const status = document.getElementById("status")!;
const params = new URLSearchParams(location.search);
const video = new Video(document.getElementById("screen") as HTMLCanvasElement);
const keyboard = new Keyboard();
const saves = new SaveStore();

/** Frames of netplay input delay when hosting, ?delay=N, which gives the other player's input time to arrive: 3, or 0 to 8 */
const inputDelay = params.has("delay") ? Math.max(0, Math.min(8, Math.round(Number(params.get("delay")) || 0))) : 3;

let player: Player | undefined;
let audio: AudioOutput | undefined;
/** Waiting for a netplay game to start, which Escape cancels */
let waiting: AbortController | undefined;

const home = new Home({
  play: (rom) => void play(rom),
  host: (rom) =>
    void startNetplay((signal) => {
      home.showStatus("Connecting...");
      return netplay.host(rom.data, inputDelay, (room) => home.showStatus(`Room ${room}: waiting for player 2 to join. Escape cancels.`), signal);
    }),
  join: (room, rom) =>
    void startNetplay((signal) => {
      home.showStatus("Connecting...");
      return netplay.join(room, rom?.data, () => home.showStatus("Waiting for the game to start. Escape cancels."), signal);
    }),
});

/** Plays a game alone, with its save. */
async function play(rom: Rom): Promise<void> {
  let emulator: Emulator;
  try {
    emulator = await Emulator.start(rom.data);
  } catch (err) {
    home.show(`Couldn't start ${rom.name}: ${message(err)}`);
    return;
  }

  // ?bench=600 measures the emulator's speed over 600 frames instead
  const benchFrames = Number(params.get("bench"));
  if (benchFrames > 0) {
    showGame(emulator.title);
    const result = bench(emulator, video, benchFrames);
    status.textContent = `${emulator.title}: ${result.frames} frames, ${result.msPerFrame.toFixed(2)} ms/frame`;
    return;
  }

  // the game's save, if it has save RAM; it can fail, and the game plays
  // without saving
  const save = await GameSave.load(emulator, rom.data, saves).catch((err) => {
    console.warn("Playing without saving:", err);
    return undefined;
  });
  await startPlayer(emulator.title || rom.name, emulator, new LocalRunner(emulator), save);
}

/** Starts a netplay game, once both players are in, or goes back home with why it didn't. */
async function startNetplay(connect: (signal: AbortSignal) => Promise<netplay.NetplayGame>): Promise<void> {
  waiting = new AbortController();
  try {
    const game = await connect(waiting.signal);
    await startPlayer(game.emulator.title, game.emulator, game.runner, undefined);
  } catch (err) {
    home.show(waiting.signal.aborted ? "" : message(err));
  } finally {
    waiting = undefined;
  }
}

async function startPlayer(title: string, emulator: Emulator, runner: FrameRunner, save: GameSave | undefined): Promise<void> {
  // one sound output for every game; it can fail, and the game plays
  // without sound
  if (!audio) {
    audio = await AudioOutput.start(emulator.sampleRate).catch((err) => {
      console.warn("Playing without sound:", err);
      return undefined;
    });
  }
  audio?.resume();

  showGame(title);
  const onStats = (stats: Stats) => {
    const parts = [title, `${stats.fps.toFixed(0)} fps`, `${stats.msPerFrame.toFixed(1)} ms/frame`, stats.status, "Escape to quit"];
    status.textContent = parts.filter(Boolean).join(" · ");
  };
  player = new Player(emulator, runner, video, keyboard, { audio, save, onStats });
  player.start();
}

function showGame(title: string): void {
  document.title = title;
  status.textContent = title;
  document.body.classList.add("playing");
}

/** Ends the game, or stops waiting for one, and goes back home. */
function quit(): void {
  player?.stop();
  player = undefined;
  waiting?.abort();
  document.title = "Super Nintendo";
  document.body.classList.remove("playing");
  home.show();
}

function message(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

window.addEventListener("keydown", (event) => {
  // browsers only start sound after a click or key press
  audio?.resume();
  if (event.code === "Escape" && (player || waiting)) {
    event.preventDefault();
    quit();
  }
});
window.addEventListener("pointerdown", () => audio?.resume());

// store the save when the page is hidden or closed
document.addEventListener("visibilitychange", () => {
  if (document.visibilityState === "hidden") {
    player?.storeSave();
  }
});
window.addEventListener("pagehide", () => player?.storeSave());

// a ROM can also be played from a URL, as ?rom=game.sfc, for testing
const romUrl = params.get("rom");
if (romUrl) {
  void fetch(romUrl)
    .then((response) => {
      if (!response.ok) {
        throw new Error(`${response.status} ${response.statusText}`);
      }
      return response.arrayBuffer();
    })
    .then((data) => play({ name: romUrl, data: new Uint8Array(data) }))
    .catch((err) => home.show(`Couldn't load ${romUrl}: ${message(err)}`));
}
