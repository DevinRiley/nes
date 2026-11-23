// Two player games over the network, with the netplay code the emulators'
// pages share (web/netplay): hosting a room, joining one, and running the
// game's frames through a rollback session.

import { type Game, Session } from "../../../web/netplay/session.js";
import { gameId, Relay } from "../../../web/netplay/relay.js";
import { Emulator } from "./emulator.js";
import type { FrameRunner } from "./runner.js";

/** The SNES's inputs are 16 bits, a bit for each of its 12 buttons */
const INPUT_BYTES = 2;

/** The relay, on the server the page came from */
function relayUrl(): string {
  const scheme = location.protocol === "https:" ? "wss:" : "ws:";
  return `${scheme}//${location.host}/relay`;
}

/** A netplay game, once both players are in, and it's started. */
export interface NetplayGame {
  emulator: Emulator;
  runner: NetplayRunner;
  /** The ROM, which, for the player who joined without one, is the host's */
  rom: Uint8Array;
}

/**
 * Hosts a game: creates a room, tells the page its code, through waiting,
 * and starts the game once the other player joins, lending them the ROM if
 * they don't have it. Aborting the signal stops waiting, and leaves.
 */
export async function host(rom: Uint8Array, inputDelay: number, waiting: (room: string) => void, signal: AbortSignal): Promise<NetplayGame> {
  const relay = await Relay.connect({ url: relayUrl(), console: "snes", game: gameId(rom), inputDelay });
  return start(relay, signal, async () => {
    waiting(relay.room);
    return (await relay.waitForStart(rom))!;
  });
}

/** Joins a game, with the ROM, or without one to borrow the host's. */
export async function join(room: string, rom: Uint8Array | undefined, waiting: () => void, signal: AbortSignal): Promise<NetplayGame> {
  const relay = await Relay.connect({ url: relayUrl(), console: "snes", room, game: rom && gameId(rom) });
  return start(relay, signal, async () => {
    waiting();
    return (await relay.waitForStart(rom))!;
  });
}

/** Waits for the game to start, then starts the emulator, leaving the room if either fails, or the signal's aborted. */
async function start(relay: Relay, signal: AbortSignal, waitForRom: () => Promise<Uint8Array>): Promise<NetplayGame> {
  const leave = () => relay.close();
  signal.addEventListener("abort", leave);
  try {
    signal.throwIfAborted();
    const rom = await waitForRom();
    signal.throwIfAborted();
    // both players' games start the same, without saves
    const emulator = await Emulator.start(rom);
    return { emulator, runner: new NetplayRunner(emulator, relay), rom };
  } catch (err) {
    relay.close();
    throw err;
  } finally {
    signal.removeEventListener("abort", leave);
  }
}

/** Runs the emulator as a netplay session's Game. */
class EmulatorGame implements Game {
  constructor(private readonly emulator: Emulator) {}

  runFrame(inputs: [number, number], headless: boolean): void {
    this.emulator.setButtons(1, inputs[0]);
    this.emulator.setButtons(2, inputs[1]);
    if (headless) {
      this.emulator.runFrameHeadless();
    } else {
      this.emulator.runFrame();
    }
  }

  saveState(slot: number): void {
    this.emulator.saveState(slot);
  }

  loadState(slot: number): void {
    this.emulator.loadState(slot);
  }

  checksum(slot: number): number {
    return this.emulator.checksum(slot);
  }
}

/** Runs a netplay game's frames through its rollback session. */
export class NetplayRunner implements FrameRunner {
  private readonly session: Session;
  /** Why the game stopped, if it has */
  private stopped: string | undefined;

  constructor(
    emulator: Emulator,
    private readonly relay: Relay,
  ) {
    this.session = new Session(new EmulatorGame(emulator), relay, {
      player: relay.player,
      inputDelay: relay.inputDelay,
      inputBytes: INPUT_BYTES,
    });
  }

  /** Which player this is, 1 or 2 */
  get playerNumber(): number {
    return this.relay.player + 1;
  }

  run(buttons: number): boolean {
    if (this.stopped) {
      return false;
    }
    try {
      return this.session.update(buttons);
    } catch (err) {
      this.stopped = err instanceof Error ? err.message : String(err);
      this.relay.close();
      return false;
    }
  }

  status(): string {
    if (this.stopped) {
      return `Netplay stopped: ${this.stopped}`;
    }
    const { rollbacks, waits } = this.session.stats;
    return `Player ${this.playerNumber} · input delay ${this.session.inputDelay} · ${rollbacks} rollbacks · ${waits} waits`;
  }

  close(): void {
    this.relay.close();
  }
}
