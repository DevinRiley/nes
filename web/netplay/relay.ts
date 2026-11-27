// Connects to the other player through the relay server (netplay/relay),
// from the browser. It's the same protocol as the Go client
// (netplay/relay/client.go): the server puts the player in a room, then
// starts the game once both players are in, and forwards each player's
// packets to the other. A player who joins without a ROM borrows the
// host's, which is sent in chunks before the game starts.

import { crc32 } from "./crc32.js";
import type { Transport } from "./session.js";

export interface RelayOptions {
  /** The relay's ws:// or wss:// URL */
  url: string;
  /** Which console the game's for, so players can't join a room for another, e.g. "snes" */
  console: string;
  /** The code of the room to join, or nothing to create one */
  room?: string;
  /** Identifies the game, from gameId; a player joining without one borrows the host's ROM */
  game?: string;
  /** The netplay input delay both players use, up to 8 frames, which the host chooses */
  inputDelay?: number;
}

/** What the server sends before the game starts. */
interface Message {
  room?: string;
  player: 0 | 1;
  start?: boolean;
  lend?: boolean;
  error?: string;
  inputDelay: number;
}

/**
 * Lent ROMs are sent in chunks of up to this many bytes, each with a
 * header: "R", then the ROM's size, the chunk's offset, and a CRC-32 of
 * the whole ROM, all 4 bytes, little endian.
 */
const ROM_CHUNK_SIZE = 32 * 1024;
const ROM_CHUNK_HEADER = 13;
const MAX_ROM_SIZE = 8 * 1024 * 1024;

/** Packets waiting to be received, beyond which, as the game isn't keeping up, more are dropped */
const MAX_QUEUED_PACKETS = 256;

/** The id of a game, to tell the server, so players can't play different games. */
export function gameId(rom: Uint8Array): string {
  return crc32(rom).toString(16).padStart(8, "0");
}

export class Relay implements Transport {
  /** The room's code, to give the other player */
  readonly room: string;
  /** 0 for the host, player 1, and 1 for the player who joined */
  readonly player: 0 | 1;
  /** The input delay the host chose, once the game's started */
  inputDelay = 0;

  private readonly inbox: (string | Uint8Array)[] = [];
  private wake: (() => void) | undefined;
  private started = false;
  private error: Error | undefined;

  private constructor(
    private readonly socket: WebSocket,
    first: Message,
    private readonly borrowing: boolean,
  ) {
    this.room = first.room ?? "";
    this.player = first.player;
  }

  /** Connects to the relay, and creates or joins a room, returning once the server's put the player in it. */
  static async connect(options: RelayOptions): Promise<Relay> {
    const url = new URL(options.url);
    url.searchParams.set("console", options.console);
    if (options.game) {
      url.searchParams.set("game", options.game);
    }
    if (options.room) {
      url.searchParams.set("room", options.room);
    } else {
      url.searchParams.set("delay", String(options.inputDelay ?? 3));
    }

    const socket = new WebSocket(url);
    socket.binaryType = "arraybuffer";
    const pending: (string | Uint8Array)[] = [];
    let wake: (() => void) | undefined;
    let closed: Error | undefined;
    socket.onmessage = (event) => {
      pending.push(typeof event.data === "string" ? event.data : new Uint8Array(event.data));
      wake?.();
    };
    socket.onclose = (event) => {
      closed = new Error(event.reason || "Couldn't connect to the netplay server");
      wake?.();
    };
    while (pending.length === 0 && !closed) {
      await new Promise<void>((resolve) => (wake = resolve));
    }
    if (pending.length === 0) {
      throw closed;
    }

    const first = parseMessage(pending.shift()!);
    const relay = new Relay(socket, first, !options.game);
    relay.inbox.push(...pending);
    socket.onmessage = (event) => relay.arrive(typeof event.data === "string" ? event.data : new Uint8Array(event.data));
    socket.onclose = (event) => relay.fail(new Error(event.reason || "The other player left"));
    if (closed) {
      relay.fail(closed);
    }
    return relay;
  }

  /**
   * Waits for the other player to join, then starts passing packets. The
   * host passes their ROM, to lend it if the other player joined without
   * one; the player borrowing it gets it back.
   */
  async waitForStart(rom?: Uint8Array): Promise<Uint8Array | undefined> {
    const start = parseMessage(await this.next());
    this.inputDelay = start.inputDelay;
    if (start.lend) {
      if (!rom) {
        throw new Error("The other player needs to borrow a ROM, but there isn't one to lend");
      }
      this.lend(rom);
    }
    if (this.borrowing) {
      rom = await this.borrow();
    }
    this.started = true;
    return rom;
  }

  /** Sends a packet to the other player. It doesn't wait: if packets are piling up, it drops it, which netplay copes with. */
  send(packet: Uint8Array<ArrayBuffer>): void {
    this.throwIfFailed();
    if (this.socket.bufferedAmount < 64 * 1024) {
      this.socket.send(packet);
    }
  }

  /** Sends a message to the other player that mustn't be dropped, however many are waiting to be sent. */
  post(message: Uint8Array<ArrayBuffer>): void {
    this.throwIfFailed();
    this.socket.send(message);
  }

  /** The next packet from the other player, or undefined if there isn't one. */
  receive(): Uint8Array | undefined {
    const packet = this.inbox.shift();
    if (packet instanceof Uint8Array) {
      return packet;
    }
    this.throwIfFailed();
    return undefined;
  }

  /** Leaves the game. */
  close(): void {
    this.socket.close(1000);
  }

  private arrive(message: string | Uint8Array): void {
    if (this.started && this.inbox.length >= MAX_QUEUED_PACKETS) {
      return;
    }
    this.inbox.push(message);
    this.wake?.();
  }

  private fail(error: Error): void {
    this.error ??= error;
    this.wake?.();
  }

  private throwIfFailed(): void {
    if (this.error) {
      throw this.error;
    }
  }

  /** Waits for the server's next message, before the game starts. */
  private async next(): Promise<string | Uint8Array> {
    while (this.inbox.length === 0) {
      this.throwIfFailed();
      await new Promise<void>((resolve) => (this.wake = resolve));
    }
    return this.inbox.shift()!;
  }

  /** Sends the ROM to the other player in chunks. */
  private lend(rom: Uint8Array): void {
    const checksum = crc32(rom);
    for (let offset = 0; offset < rom.length; offset += ROM_CHUNK_SIZE) {
      const data = rom.subarray(offset, offset + ROM_CHUNK_SIZE);
      const chunk = new Uint8Array(ROM_CHUNK_HEADER + data.length);
      const view = new DataView(chunk.buffer);
      chunk[0] = "R".charCodeAt(0);
      view.setUint32(1, rom.length, true);
      view.setUint32(5, offset, true);
      view.setUint32(9, checksum, true);
      chunk.set(data, ROM_CHUNK_HEADER);
      this.socket.send(chunk);
    }
  }

  /** Receives the host's ROM, and checks it arrived intact. */
  private async borrow(): Promise<Uint8Array> {
    let rom: Uint8Array | undefined;
    let checksum = 0;
    let received = 0;
    while (!rom || received < rom.length) {
      const chunk = await this.next();
      if (!(chunk instanceof Uint8Array) || chunk.length < ROM_CHUNK_HEADER || chunk[0] !== "R".charCodeAt(0)) {
        throw new Error("Expected the host's ROM");
      }
      const view = new DataView(chunk.buffer, chunk.byteOffset);
      const size = view.getUint32(1, true);
      const offset = view.getUint32(5, true);
      const data = chunk.subarray(ROM_CHUNK_HEADER);
      if (!rom) {
        if (size === 0 || size > MAX_ROM_SIZE) {
          throw new Error(`The host's ROM is too big: ${size} bytes`);
        }
        rom = new Uint8Array(size);
        checksum = view.getUint32(9, true);
      }
      if (size !== rom.length || offset + data.length > rom.length) {
        throw new Error("The host's ROM arrived garbled");
      }
      rom.set(data, offset);
      received += data.length;
    }
    if (crc32(rom) !== checksum) {
      throw new Error("The host's ROM arrived garbled");
    }
    return rom;
  }
}

function parseMessage(data: string | Uint8Array): Message {
  if (typeof data !== "string") {
    throw new Error("Unexpected message from the netplay server");
  }
  const message = JSON.parse(data) as Message;
  if (message.error) {
    throw new Error(message.error);
  }
  return message;
}
