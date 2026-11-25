// The home screen: choosing a game, from the library of ones given before,
// shown as their boxes, or a new ROM, and how to play it: alone, hosting a
// netplay game, or joining one, with a ROM or borrowing the host's.

import { CoverFlow } from "./cover-flow.js";
import type { Console } from "./emulator.js";
import { artUrls, nameGame, shortName } from "./game-names.js";
import { type Game, Library } from "./library.js";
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
  private games: Game[] = [];
  private busy = false;

  private readonly library: Library;
  private readonly covers: CoverFlow;
  private readonly message = element<HTMLElement>("message");
  private readonly playButton = element<HTMLButtonElement>("play");
  private readonly hostButton = element<HTMLButtonElement>("host");
  private readonly joinButton = element<HTMLButtonElement>("join");
  private readonly removeButton = element<HTMLButtonElement>("remove");
  private readonly dialog = element<HTMLDialogElement>("joining");
  private readonly room = element<HTMLInputElement>("room");

  constructor(
    private readonly console: Console,
    private readonly actions: HomeActions,
  ) {
    this.library = new Library(console.id);
    this.covers = new CoverFlow(
      element("covers"),
      () => this.update(),
      () => this.playButton.click(),
    );
    element<HTMLElement>("console").textContent = console.name;
    element<HTMLElement>("keys").textContent = `${console.keyHelp}, F3 shows the speed, and Escape quits back here`;
    // netplay's options in the URL carry over
    element<HTMLAnchorElement>("consoles").search = location.search;
    const input = element<HTMLInputElement>("rom");
    input.accept = console.extensions.join(",");
    pickRoms(input, document.body, (rom) => void this.add(rom));

    this.playButton.addEventListener("click", () => this.start((game) => this.actions.play(game)));
    this.hostButton.addEventListener("click", () => this.start((game) => this.actions.host(game)));
    this.removeButton.addEventListener("click", () => void this.remove());
    window.addEventListener("keydown", (event) => this.keyDown(event));

    // joining asks for the room's code first
    this.joinButton.addEventListener("click", () => {
      this.room.value = "";
      this.dialog.returnValue = ""; // so Escape cancels, even after a join
      this.dialog.showModal();
    });
    this.dialog.addEventListener("close", () => {
      if (this.dialog.returnValue === "join") {
        this.busy = true;
        this.update();
        this.actions.join(this.room.value.trim().toUpperCase(), this.game);
      }
    });
    this.update();
    void this.load();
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

  /** The chosen game */
  private get game(): Game | undefined {
    return this.games[this.covers.index];
  }

  private showError(text: string): void {
    this.message.textContent = text;
    this.message.className = "";
  }

  /** Shows the library, with the game last played chosen, then names any games that haven't been yet. */
  private async load(): Promise<void> {
    try {
      this.games = await this.library.games();
    } catch (err) {
      console.warn("Couldn't open the library:", err);
      return;
    }
    const last = this.games.reduce<Game | undefined>((latest, game) => (game.played > (latest?.played ?? -1) ? game : latest), undefined);
    this.showCovers(last);
    for (const game of this.games.filter((game) => game.title === undefined)) {
      void this.name(game);
    }
  }

  /** Adds a ROM to the library, and chooses it. */
  private async add(rom: Rom): Promise<void> {
    this.showError("");
    let game: Game;
    try {
      game = (await this.library.add(rom)).game;
    } catch (err) {
      // without a library, it can still be played
      console.warn("Couldn't add the game to the library:", err);
      game = { key: rom.name, name: rom.name, data: rom.data, played: 0 };
    }
    if (!this.games.some((known) => known.key === game.key)) {
      this.games.push(game);
    }
    this.showCovers(game);
    if (game.title === undefined) {
      void this.name(game);
    }
  }

  /** Looks a game's name up, to show its box. */
  private async name(game: Game): Promise<void> {
    const title = await nameGame(this.console.database, game.data);
    if (title !== undefined) {
      game.title = title;
      await this.library.store(game).catch(() => {});
      this.showCovers(this.game);
    }
  }

  private async remove(): Promise<void> {
    const game = this.game;
    if (!game) {
      return;
    }
    await this.library.remove(game).catch((err) => console.warn("Couldn't remove the game:", err));
    const index = this.covers.index;
    this.games = this.games.filter((known) => known !== game);
    this.showCovers(this.games[Math.min(index, this.games.length - 1)]);
  }

  /** Shows the games' boxes, in order of their names, with one chosen. */
  private showCovers(chosen: Game | undefined): void {
    const caption = (game: Game) => (game.title ? shortName(game.title) : game.name.replace(/\.[^.]*$/, ""));
    this.games.sort((a, b) => caption(a).localeCompare(caption(b)));
    this.covers.show(
      this.games.map((game) => ({ caption: caption(game), pictures: game.title ? artUrls(this.console.database, game.title) : [] })),
      chosen ? this.games.indexOf(chosen) : 0,
    );
    this.update();
  }

  private start(action: (game: Game) => void): void {
    const game = this.game;
    if (!game || this.busy) {
      return;
    }
    this.busy = true;
    this.update();
    game.played = Date.now();
    void this.library.store(game).catch(() => {});
    action(game);
  }

  /** Arrows move through the boxes, and Enter plays the chosen one, while the home screen's showing. */
  private keyDown(event: KeyboardEvent): void {
    const home = !document.body.classList.contains("playing") && !this.dialog.open && !this.busy;
    if (!home || event.altKey || event.ctrlKey || event.metaKey) {
      return;
    }
    const focus = document.activeElement;
    const onControl = focus instanceof HTMLButtonElement || focus instanceof HTMLInputElement || focus instanceof HTMLAnchorElement;
    if (event.code === "ArrowLeft" || event.code === "ArrowRight") {
      event.preventDefault();
      this.covers.move(event.code === "ArrowLeft" ? -1 : 1);
    } else if (event.code === "Enter" && !onControl && this.game) {
      event.preventDefault();
      this.playButton.click();
    }
  }

  /** Playing and hosting need a game, and joining can borrow the host's, but not while a game's starting. */
  private update(): void {
    this.playButton.disabled = this.busy || !this.game;
    this.hostButton.disabled = this.busy || !this.game;
    this.joinButton.disabled = this.busy;
    this.removeButton.hidden = !this.game;
  }
}
