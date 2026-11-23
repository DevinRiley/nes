// Keeps games' saves in the browser, in IndexedDB, keyed by a hash of each
// game's ROM, so a game finds its save whatever its file's called. Games
// save by writing to the cartridge's RAM at any time, so a game's save is
// checked about once a second, and when it ends.

import type { Emulator } from "./emulator.js";

/** How often to check whether the game's saved, in frames */
const CHECK_FRAMES = 60;

/** Saves in IndexedDB, by key. */
export class SaveStore {
  private db: Promise<IDBDatabase> | undefined;

  async load(key: string): Promise<Uint8Array | undefined> {
    const data = await this.run<ArrayBuffer | undefined>("readonly", (store) => store.get(key));
    return data ? new Uint8Array(data) : undefined;
  }

  async store(key: string, data: Uint8Array): Promise<void> {
    await this.run("readwrite", (store) => store.put(data.slice().buffer, key));
  }

  private open(): Promise<IDBDatabase> {
    this.db ??= new Promise((resolve, reject) => {
      const request = indexedDB.open("snes-saves", 1);
      request.onupgradeneeded = () => request.result.createObjectStore("saves");
      request.onsuccess = () => resolve(request.result);
      request.onerror = () => reject(request.error);
    });
    return this.db;
  }

  private async run<T>(mode: IDBTransactionMode, makeRequest: (store: IDBObjectStore) => IDBRequest): Promise<T> {
    const db = await this.open();
    return new Promise((resolve, reject) => {
      const request = makeRequest(db.transaction("saves", mode).objectStore("saves"));
      request.onsuccess = () => resolve(request.result as T);
      request.onerror = () => reject(request.error);
    });
  }
}

/** A game's save: loaded into the emulator when it starts, and stored when it changes. */
export class GameSave {
  private frames = 0;

  private constructor(
    private readonly emulator: Emulator,
    private readonly store: SaveStore,
    private readonly key: string,
    /** What was last loaded or stored, to tell when it changes */
    private stored: Uint8Array,
  ) {}

  /** Loads a game's save into the emulator, if the game has save RAM. */
  static async load(emulator: Emulator, rom: Uint8Array, store: SaveStore): Promise<GameSave | undefined> {
    if (emulator.saveRam().length === 0) {
      return undefined;
    }
    const key = await hash(rom);
    const data = await store.load(key);
    if (data) {
      emulator.loadSaveRam(data);
    }
    return new GameSave(emulator, store, key, emulator.saveRam());
  }

  /** Counts a frame, checking every so often whether the game saved. */
  frameRan(): void {
    if (++this.frames % CHECK_FRAMES === 0) {
      this.storeIfChanged();
    }
  }

  storeIfChanged(): void {
    const ram = this.emulator.saveRam();
    if (equal(ram, this.stored)) {
      return;
    }
    this.stored = ram;
    this.store.store(this.key, ram).catch((err) => console.warn("Couldn't store the game's save:", err));
  }
}

/** A hex SHA-256 of some bytes. */
async function hash(data: Uint8Array): Promise<string> {
  // sliced, as hashing takes bytes in an ArrayBuffer of their own
  const digest = new Uint8Array(await crypto.subtle.digest("SHA-256", data.slice()));
  return Array.from(digest, (byte) => byte.toString(16).padStart(2, "0")).join("");
}

function equal(a: Uint8Array, b: Uint8Array): boolean {
  return a.length === b.length && a.every((byte, i) => byte === b[i]);
}
