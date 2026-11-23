// The page: a home screen to choose a ROM on, and the game, which Escape
// quits, back to the home screen.

import { AudioOutput } from "./audio.js";
import { bench } from "./bench.js";
import { Emulator } from "./emulator.js";
import { Keyboard } from "./input.js";
import { Player, type Stats } from "./player.js";
import { pickRoms, type Rom } from "./rom-picker.js";
import { GameSave, SaveStore } from "./saves.js";
import { Video } from "./video.js";

function element<T extends HTMLElement>(id: string): T {
  const found = document.getElementById(id);
  if (!found) {
    throw new Error(`The page has no #${id}`);
  }
  return found as T;
}

const message = element<HTMLElement>("message");
const status = element<HTMLElement>("status");
const params = new URLSearchParams(location.search);
const video = new Video(element<HTMLCanvasElement>("screen"));
const keyboard = new Keyboard();
const saves = new SaveStore();
let player: Player | undefined;
let audio: AudioOutput | undefined;

/** Shows the game, rather than the home screen. */
function showGame(title: string): void {
  document.title = title;
  status.textContent = title;
  document.body.classList.add("playing");
}

/** Goes back to the home screen, with a message, like why a ROM didn't load. */
function showHome(text = "or drop a .sfc or .smc file here"): void {
  player?.stop();
  player = undefined;
  document.title = "Super Nintendo";
  message.textContent = text;
  document.body.classList.remove("playing");
}

async function play(rom: Rom): Promise<void> {
  player?.stop();
  let emulator: Emulator;
  try {
    emulator = await Emulator.start(rom.data);
  } catch (err) {
    showHome(`Couldn't start ${rom.name}: ${err instanceof Error ? err.message : err}`);
    return;
  }
  const title = emulator.title || rom.name;
  showGame(title);

  // ?bench=600 measures the emulator's speed over 600 frames instead
  const benchFrames = Number(params.get("bench"));
  if (benchFrames > 0) {
    const result = bench(emulator, video, benchFrames);
    status.textContent = `${title}: ${result.frames} frames, ${result.msPerFrame.toFixed(2)} ms/frame`;
    return;
  }

  // one sound output for every game; it can fail, and the game plays
  // without sound
  if (!audio) {
    audio = await AudioOutput.start(emulator.sampleRate).catch((err) => {
      console.warn("Playing without sound:", err);
      return undefined;
    });
  }
  audio?.resume();

  // the game's save, if it has save RAM; it can fail, and the game plays
  // without saving
  const save = await GameSave.load(emulator, rom.data, saves).catch((err) => {
    console.warn("Playing without saving:", err);
    return undefined;
  });

  const showStats = (stats: Stats) => {
    status.textContent = `${title} · ${stats.fps.toFixed(0)} fps · ${stats.msPerFrame.toFixed(1)} ms/frame · Escape to quit`;
  };
  player = new Player(emulator, video, keyboard, audio, save, showStats);
  player.start();
}

pickRoms(element<HTMLInputElement>("rom"), document.body, (rom) => void play(rom));

window.addEventListener("keydown", (event) => {
  // browsers only start sound after a click or key press
  audio?.resume();
  if (event.code === "Escape" && document.body.classList.contains("playing")) {
    event.preventDefault();
    showHome();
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

// a ROM can also be loaded from a URL, as ?rom=game.sfc, for testing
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
    .catch((err) => showHome(`Couldn't load ${romUrl}: ${err.message}`));
}
