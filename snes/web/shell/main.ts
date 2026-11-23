// The page: choose a ROM, and play it.

import { AudioOutput } from "./audio.js";
import { bench } from "./bench.js";
import { Emulator } from "./emulator.js";
import { Keyboard } from "./input.js";
import { Player, type Stats } from "./player.js";
import { pickRoms, type Rom } from "./rom-picker.js";
import { Video } from "./video.js";

function element<T extends HTMLElement>(id: string): T {
  const found = document.getElementById(id);
  if (!found) {
    throw new Error(`The page has no #${id}`);
  }
  return found as T;
}

const status = element<HTMLElement>("status");
const params = new URLSearchParams(location.search);
const video = new Video(element<HTMLCanvasElement>("screen"));
const keyboard = new Keyboard();
let player: Player | undefined;
let audio: AudioOutput | undefined;

async function play(rom: Rom): Promise<void> {
  player?.stop();
  let emulator: Emulator;
  try {
    emulator = await Emulator.start(rom.data);
  } catch (err) {
    status.textContent = `Couldn't start ${rom.name}: ${err instanceof Error ? err.message : err}`;
    return;
  }

  // ?bench=600 measures the emulator's speed over 600 frames instead
  const benchFrames = Number(params.get("bench"));
  if (benchFrames > 0) {
    const result = bench(emulator, video, benchFrames);
    status.textContent = `${emulator.title}: ${result.frames} frames, ${result.msPerFrame.toFixed(2)} ms/frame`;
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

  const title = emulator.title || rom.name;
  document.title = title;
  status.textContent = title;
  const showStats = (stats: Stats) => {
    status.textContent = `${title} · ${stats.fps.toFixed(0)} fps · ${stats.msPerFrame.toFixed(1)} ms/frame`;
  };
  player = new Player(emulator, video, keyboard, audio, showStats);
  player.start();
  document.body.classList.add("playing");
}

pickRoms(element<HTMLInputElement>("rom"), document.body, (rom) => void play(rom));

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
    .catch((err) => (status.textContent = `Couldn't load ${romUrl}: ${err.message}`));
}

// browsers only start sound after a click or key press
for (const event of ["keydown", "pointerdown"]) {
  window.addEventListener(event, () => audio?.resume());
}
