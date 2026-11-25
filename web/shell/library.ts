// The games the page has been given, kept in the browser, in IndexedDB, so
// they can be chosen again without finding their files.

import { crc32 } from "../netplay/crc32.js";
import type { Rom } from "./rom-picker.js";

export interface Game extends Rom {
  /** Identifies it in the library: a CRC-32 of its ROM, in hex */
  readonly key: string;
  /** Its name in libretro's database, if it's known, e.g. "Contra (USA)" */
  title?: string;
  /** When it was last played, in milliseconds since 1970, or 0 */
  played: number;
}

export class Library {
  private db: Promise<IDBDatabase> | undefined;

  /** Each console keeps its games in a database of its own. */
  constructor(private readonly console: string) {}

  async games(): Promise<Game[]> {
    const games = await this.run<Game[]>("readonly", (store) => store.getAll());
    return games.map((game) => ({ ...game, data: new Uint8Array(game.data) }));
  }

  /** Adds a game, or returns the one already there. */
  async add(rom: Rom): Promise<{ game: Game; added: boolean }> {
    const key = crc32(rom.data).toString(16).padStart(8, "0");
    const found = await this.run<Game | undefined>("readonly", (store) => store.get(key));
    if (found) {
      return { game: { ...found, data: new Uint8Array(found.data) }, added: false };
    }
    const game: Game = { key, name: rom.name, data: rom.data, played: 0 };
    await this.store(game);
    return { game, added: true };
  }

  async store(game: Game): Promise<void> {
    await this.run("readwrite", (store) => store.put(game, game.key));
  }

  async remove(game: Game): Promise<void> {
    await this.run("readwrite", (store) => store.delete(game.key));
  }

  private open(): Promise<IDBDatabase> {
    this.db ??= new Promise((resolve, reject) => {
      const request = indexedDB.open(`${this.console}-library`, 1);
      request.onupgradeneeded = () => request.result.createObjectStore("games");
      request.onsuccess = () => resolve(request.result);
      request.onerror = () => reject(request.error);
    });
    return this.db;
  }

  private async run<T>(mode: IDBTransactionMode, makeRequest: (store: IDBObjectStore) => IDBRequest): Promise<T> {
    const db = await this.open();
    return new Promise((resolve, reject) => {
      const request = makeRequest(db.transaction("games", mode).objectStore("games"));
      request.onsuccess = () => resolve(request.result as T);
      request.onerror = () => reject(request.error);
    });
  }
}
