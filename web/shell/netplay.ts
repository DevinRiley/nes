// Two player games over the network, with the netplay code
// (web/netplay): hosting a room, joining one, and running the
// game's frames through a rollback session.

import { type Game, Session } from "../netplay/session.js";
import { DirectTransport } from "../netplay/direct.js";
import { Relay } from "../netplay/relay.js";
import type { Console, Emulator } from "./emulator.js";
import type { Buttons } from "./controllers.js";
import type { FrameRunner } from "./runner.js";

/** The relay, on the server the page came from */
function relayUrl(): string {
  const scheme = location.protocol === "https:" ? "wss:" : "ws:";
  return `${scheme}//${location.host}/relay`;
}

/**
 * How the players find a way to connect directly: STUN servers tell each
 * player the address the internet sees them at, to give the other. Without
 * them, players can still connect directly on the same network, and
 * otherwise play through the relay. ?stun=none leaves them out, and
 * ?direct=0 doesn't try to connect directly at all.
 */
function directConfiguration(): RTCConfiguration | undefined {
  const params = new URLSearchParams(location.search);
  if (params.get("direct") === "0") {
    return undefined;
  }
  const stun = params.get("stun") ?? "stun:stun.l.google.com:19302";
  return { iceServers: stun === "none" ? [] : [{ urls: stun }] };
}

/** A netplay game, once both players are in, and it's started. */
export interface NetplayGame {
  emulator: Emulator;
  runner: NetplayRunner;
}

/**
 * Hosts a game: creates a room, tells the page its code, through waiting,
 * and starts the game once the other player joins, lending them the ROM if
 * they don't have it. Aborting the signal stops waiting, and leaves.
 */
export async function host(console: Console, rom: Uint8Array, inputDelay: number, waiting: (room: string) => void, signal: AbortSignal): Promise<NetplayGame> {
  const game = await gameId(console, rom);
  const relay = await Relay.connect({ url: relayUrl(), console: console.id, game, inputDelay });
  return start(console, relay, signal, async () => {
    waiting(relay.room);
    return (await relay.waitForStart(rom))!;
  });
}

/** Joins a game, with the ROM, or without one to borrow the host's. */
export async function join(console: Console, room: string, rom: Uint8Array | undefined, waiting: () => void, signal: AbortSignal): Promise<NetplayGame> {
  const game = rom && (await gameId(console, rom));
  const relay = await Relay.connect({ url: relayUrl(), console: console.id, room, game });
  return start(console, relay, signal, async () => {
    waiting();
    return (await relay.waitForStart(rom))!;
  });
}

/** The id of a ROM's game, which also checks it's a game, before finding a player for it. */
async function gameId(console: Console, rom: Uint8Array): Promise<string> {
  const emulator = await console.start(rom);
  const id = emulator.gameId;
  emulator.close();
  return id;
}

/** Waits for the game to start, then starts the emulator, leaving the room if either fails, or the signal's aborted. */
async function start(console: Console, relay: Relay, signal: AbortSignal, waitForRom: () => Promise<Uint8Array>): Promise<NetplayGame> {
  const leave = () => relay.close();
  signal.addEventListener("abort", leave);
  try {
    signal.throwIfAborted();
    const rom = await waitForRom();
    signal.throwIfAborted();
    // both players' games start the same, without saves
    const emulator = await console.start(rom);
    const configuration = directConfiguration();
    const transport = configuration ? new DirectTransport(relay, relay.player, configuration) : relay;
    return { emulator, runner: new NetplayRunner(emulator, transport, relay, console.inputBytes) };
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
  private problem = "";

  constructor(
    emulator: Emulator,
    private readonly transport: Relay | DirectTransport,
    private readonly relay: Relay,
    inputBytes: 1 | 2,
  ) {
    this.session = new Session(new EmulatorGame(emulator), transport, {
      player: relay.player,
      inputDelay: relay.inputDelay,
      inputBytes,
    });
  }

  /** Which player this is, 1 or 2 */
  get playerNumber(): number {
    return this.relay.player + 1;
  }

  /** Both of this computer's controllers are the one player's. */
  run(buttons: Buttons): boolean {
    if (this.problem) {
      return false;
    }
    try {
      return this.session.update(buttons[0] | buttons[1]);
    } catch (err) {
      this.problem = err instanceof Error ? err.message : String(err);
      this.transport.close();
      return false;
    }
  }

  status(): string {
    const { rollbacks, waits } = this.session.stats;
    const route = this.transport instanceof DirectTransport && this.transport.direct ? "direct" : "relayed";
    return `Player ${this.playerNumber} · ${route} · input delay ${this.session.inputDelay} · ${rollbacks} rollbacks · ${waits} waits`;
  }

  stopped(): string {
    return this.problem && `Netplay stopped: ${this.problem}`;
  }

  close(): void {
    this.transport.close();
  }
}
