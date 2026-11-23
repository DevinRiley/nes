// Save states: the whole emulator's state, saved and loaded whenever the
// player likes, in any game, whether or not it has saves of its own. Each
// game has one, kept in the browser next to its save.

import type { Emulator } from "./emulator.js";
import type { SaveStore } from "./saves.js";

export class SaveStates {
  private readonly key: string;

  /** gameKey is the key the game's save is kept by. */
  constructor(
    private readonly emulator: Emulator,
    private readonly store: SaveStore,
    gameKey: string,
  ) {
    this.key = `state:${gameKey}`;
  }

  /** Saves the state, returning what to tell the player. */
  async save(): Promise<string> {
    if (!this.emulator.exportState) {
      return "No save states for this console yet";
    }
    await this.store.store(this.key, this.emulator.exportState());
    return "Saved state";
  }

  /**
   * Loads the state, returning what to tell the player. The game can be
   * quit while it's read from the browser, so it's only loaded if playing
   * still says so.
   */
  async load(playing: () => boolean): Promise<string> {
    if (!this.emulator.importState) {
      return "No save states for this console yet";
    }
    const data = await this.store.load(this.key);
    if (!data) {
      return "No saved state for this game: F5 saves one";
    }
    if (playing()) {
      this.emulator.importState(data);
    }
    return "Loaded state";
  }
}
