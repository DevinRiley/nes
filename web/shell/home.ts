// The home screen: choosing a ROM, and how to play it: alone, hosting a
// netplay game, or joining one, with a ROM or borrowing the host's.

import type { Console } from "./emulator.js";
import { pickRoms, type Rom } from "./rom-picker.js";

/** What the home screen asks the page to do */
export interface HomeActions {
  play(rom: Rom): void;
  host(rom: Rom): void;
  /** Joins a room, with a ROM, or without one, to borrow the host's */
  join(room: string, rom: Rom | undefined): void;
}

function element<T extends HTMLElement>(id: string): T {
  const found = document.getElementById(id);
  if (!found) {
    throw new Error(`The page has no #${id}`);
  }
  return found as T;
}

export class Home {
  private rom: Rom | undefined;
  private busy = false;

  private readonly romName = element<HTMLElement>("rom-name");
  private readonly message = element<HTMLElement>("message");
  private readonly playButton = element<HTMLButtonElement>("play");
  private readonly hostButton = element<HTMLButtonElement>("host");
  private readonly joinButton = element<HTMLButtonElement>("join");
  private readonly dialog = element<HTMLDialogElement>("joining");
  private readonly room = element<HTMLInputElement>("room");

  constructor(console: Console, actions: HomeActions) {
    const extensions = console.extensions.join(" or ");
    element<HTMLElement>("console").textContent = console.name;
    element<HTMLElement>("keys").textContent = `${console.keyHelp}, F3 shows the speed, and Escape quits back here`;
    element<HTMLElement>("other").textContent = console.other.text;
    element<HTMLAnchorElement>("other-link").href = console.other.href;
    this.romName.textContent = `or drop a ${extensions} file here. To join a game, you can borrow the host's.`;
    const input = element<HTMLInputElement>("rom");
    input.accept = console.extensions.join(",");
    pickRoms(input, document.body, (rom) => {
      this.rom = rom;
      this.romName.textContent = rom.name;
      this.showError("");
      this.update();
    });
    this.playButton.addEventListener("click", () => this.rom && this.start(() => actions.play(this.rom!)));
    this.hostButton.addEventListener("click", () => this.rom && this.start(() => actions.host(this.rom!)));

    // joining asks for the room's code first
    this.joinButton.addEventListener("click", () => {
      this.room.value = "";
      this.dialog.returnValue = ""; // so Escape cancels, even after a join
      this.dialog.showModal();
    });
    this.dialog.addEventListener("close", () => {
      if (this.dialog.returnValue === "join") {
        this.start(() => actions.join(this.room.value.trim().toUpperCase(), this.rom));
      }
    });
    this.update();
  }

  /** Shows the home screen again, after a game, or one failing to start, with why. */
  show(error = ""): void {
    this.busy = false;
    this.showError(error);
    this.update();
  }

  /** Shows what's happening while a game starts, like waiting for the other player. */
  showStatus(text: string): void {
    this.message.textContent = text;
    this.message.className = "status";
  }

  private showError(text: string): void {
    this.message.textContent = text;
    this.message.className = "";
  }

  private start(action: () => void): void {
    this.busy = true;
    this.update();
    action();
  }

  /** Playing and hosting need a ROM, and joining can borrow the host's, but not while a game's starting. */
  private update(): void {
    this.playButton.disabled = this.busy || !this.rom;
    this.hostButton.disabled = this.busy || !this.rom;
    this.joinButton.disabled = this.busy;
  }
}
