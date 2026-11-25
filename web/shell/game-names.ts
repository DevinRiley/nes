// Identifies games by their ROM's checksum, from libretro's database of
// them (CC BY-SA 4.0), which names each game as the No-Intro project does,
// e.g. "Contra (USA)". That's also what libretro names its pictures of them.

import { crc32 } from "../netplay/crc32.js";

/** Where a console's games are found: its name in libretro's database and thumbnails */
export interface GameDatabase {
  /** e.g. "Nintendo - Nintendo Entertainment System" */
  readonly system: string;
  /** The ROM without any header that isn't part of the game, which the database's checksums are of */
  headerless(rom: Uint8Array): Uint8Array;
}

const DATABASE = "https://raw.githubusercontent.com/libretro/libretro-database/master/metadat/no-intro/";

/** Each game's name, by its ROM's CRC-32, from a database in the ClrMamePro format: game ( name "..." rom ( ... crc 1234ABCD ... ) ). */
export function parseNames(text: string): Map<number, string> {
  const names = new Map<number, string>();
  for (const game of text.split(/^game \(/m).slice(1)) {
    const name = /^\s*name "((?:[^"\\]|\\.)*)"/.exec(game)?.[1];
    if (name === undefined) {
      continue;
    }
    for (const [, crc] of game.matchAll(/\bcrc ([0-9A-Fa-f]{8})\b/g)) {
      names.set(Number.parseInt(crc, 16), name);
    }
  }
  return names;
}

const loaded = new Map<string, Promise<Map<number, string>>>();

/** Looks a game's name up, or returns undefined if it isn't known, or the database can't be loaded. */
export async function nameGame(database: GameDatabase, rom: Uint8Array): Promise<string | undefined> {
  let names = loaded.get(database.system);
  if (!names) {
    names = fetch(`${DATABASE}${encodeURIComponent(database.system)}.dat`).then(async (response) => {
      if (!response.ok) {
        throw new Error(`the game database: ${response.status}`);
      }
      return parseNames(await response.text());
    });
    // tried again next time, if it fails
    names.catch(() => loaded.delete(database.system));
    loaded.set(database.system, names);
  }
  try {
    const known = await names;
    return known.get(crc32(database.headerless(rom))) ?? known.get(crc32(rom));
  } catch (err) {
    console.warn("Couldn't name the game:", err);
    return undefined;
  }
}

/** A game's name without its region and version, e.g. "Contra" for "Contra (USA)". */
export function shortName(name: string): string {
  return name.replace(/\s*[([].*$/, "") || name;
}

const THUMBNAILS = "https://raw.githubusercontent.com/libretro-thumbnails/";

/** Where pictures of a game are: its box's front, then its title screen. */
export function artUrls(database: GameDatabase, name: string): string[] {
  const repository = database.system.replaceAll(" ", "_");
  // libretro's files replace these characters
  const file = encodeURIComponent(`${name.replace(/[&*/:`<>?\\|"]/g, "_")}.png`);
  return ["Named_Boxarts", "Named_Titles"].map((kind) => `${THUMBNAILS}${repository}/master/${kind}/${file}`);
}
