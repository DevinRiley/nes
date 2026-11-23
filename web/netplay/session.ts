// Runs a two player game over a network with rollback, the technique
// fighting games use to hide network latency. It's a port of the Go
// netplay package (netplay/netplay.go), which the NES's player uses, for
// the players that run in the browser, and works for any console.
//
// Each player runs the whole game. Every frame, a player's own input is
// sent to the other player, and applied a few frames later (the input
// delay), which hides some of the latency. When the other player's input
// for a frame hasn't arrived by the time it's needed, the session guesses
// it's the same as their last input, which it usually is, and runs the
// frame anyway. When the real input arrives and the guess was wrong, the
// session loads the state from before that frame and runs the frames
// since then again, headless, with the right input, then carries on.
//
// Both players' games have to be deterministic, giving exactly the same
// results for the same inputs, which the session checks by comparing
// checksums of the state.
//
// See: https://en.wikipedia.org/wiki/Netcode#Rollback

import { type Checksum, decodePacket, encodePacket } from "./packet.js";

/** What a session runs. */
export interface Game {
  /** Runs a frame with both players' inputs. Headless frames are being run again after a rollback, so nobody will see or hear them. */
  runFrame(inputs: [number, number], headless: boolean): void;
  /** Saves the state in a slot, from 0 to STATE_SLOTS - 1, and loads the state in a slot. */
  saveState(slot: number): void;
  loadState(slot: number): void;
  /** A checksum of the state saved in a slot, to compare with the other player's. */
  checksum(slot: number): number;
}

/** How many saved states a Game needs to keep: the states for frames it might roll back to. */
export const STATE_SLOTS = 16;

/** Sends packets to the other player, and receives theirs. Packets can be lost, duplicated, or arrive out of order. */
export interface Transport {
  send(packet: Uint8Array<ArrayBuffer>): void;
  /** The next packet from the other player, or undefined if there isn't one. It doesn't wait, and throws if the connection's ended. */
  receive(): Uint8Array | undefined;
}

export class DesyncError extends Error {
  constructor() {
    super("The players' games don't match anymore");
  }
}

export interface Options {
  /** 0 for player 1, or 1 for player 2. Both sides must agree. */
  player: 0 | 1;
  /** How many frames later than they're pressed inputs are applied, which gives them time to reach the other player and makes rollbacks rarer. Both sides must use the same. */
  inputDelay: number;
  /** How many bytes a frame's input is: 1 for the NES, and 2 for the SNES */
  inputBytes: 1 | 2;
  /** The most frames to roll back, up to 14. When the other player's input is later than that, the game waits for it. 8 by default. */
  maxRollback?: number;
}

/** Counts of what a session has done, for showing how netplay is going. */
export interface Stats {
  /** The next frame to run */
  frame: number;
  /** How many times a guess was wrong */
  rollbacks: number;
  /** Frames run again after rollbacks */
  rolledBackFrames: number;
  /** The frames run again in the last rollback */
  lastRollback: number;
  /** Updates that waited for the other player */
  waits: number;
  /** Updates skipped to let the other player catch up */
  skips: number;
}

/**
 * The session keeps this many frames of inputs and states. It has to be
 * more than the most frames that can be rolled back, plus the input delay,
 * plus the inputs that can be waiting to be acknowledged.
 */
const HISTORY_SIZE = 128;

/** The most inputs sent in one packet */
const MAX_INPUTS_PER_PACKET = 64;

/** How often, in frames, players compare checksums */
const CHECKSUM_INTERVAL = 30;

const NO_CHECKSUM: Checksum = { frame: -1, value: 0 };

/** One player's side of a two player game. */
export class Session {
  private readonly player: 0 | 1;
  private readonly delay: number;
  private readonly inputBytes: 1 | 2;
  private readonly maxRollback: number;

  /** The next frame to run */
  private frame = 0;

  /**
   * Both players' inputs, by frame. Local inputs are known for frames
   * before localKnown, and the other player's before remoteKnown. Before
   * the input delay, both players' inputs are 0.
   */
  private readonly inputs = [new Array<number>(HISTORY_SIZE).fill(0), new Array<number>(HISTORY_SIZE).fill(0)];
  private localKnown: number;
  private remoteKnown: number;

  /**
   * The other player's inputs the session guessed for frames it ran
   * before knowing them, and the earliest frame that has to be run again
   * because a guess was wrong, or -1 if none does
   */
  private readonly guesses = new Array<number>(HISTORY_SIZE).fill(0);
  private rollbackTo = -1;

  /** The other player has our inputs for frames before remoteAcked */
  private remoteAcked = 0;

  /** What the other player last told us: the frame they're on, and how far ahead of us they think they are */
  private remoteFrame = 0;
  private remoteAdvantage = 0;

  /**
   * Checksums of the state at the start of every CHECKSUM_INTERVAL frames,
   * once both players' inputs before it are known, by frame, ours and the
   * other player's
   */
  private readonly localChecksums = new Array<Checksum>(HISTORY_SIZE).fill(NO_CHECKSUM);
  private readonly remoteChecksums = new Array<Checksum>(HISTORY_SIZE).fill(NO_CHECKSUM);
  /** Ours, to send */
  private latestChecksum = NO_CHECKSUM;
  private nextChecksum = CHECKSUM_INTERVAL;
  private desynced = false;

  private skippedLast = false;
  private readonly counts: Stats = { frame: 0, rollbacks: 0, rolledBackFrames: 0, lastRollback: 0, waits: 0, skips: 0 };

  /** Starts a session from frame 0. Both players' games have to start in the same state. */
  constructor(
    private readonly game: Game,
    private readonly transport: Transport,
    options: Options,
  ) {
    this.player = options.player;
    this.delay = options.inputDelay;
    this.inputBytes = options.inputBytes;
    // the checksum of a frame up to maxRollback+1 frames ago can be needed
    this.maxRollback = Math.min(options.maxRollback ?? 8, STATE_SLOTS - 2);
    this.localKnown = this.delay;
    this.remoteKnown = this.delay;
  }

  get stats(): Stats {
    return { ...this.counts, frame: this.frame };
  }

  get inputDelay(): number {
    return this.delay;
  }

  /** Frames before this have both players' real inputs, so they'll never be run again. */
  get confirmed(): number {
    return Math.min(this.remoteKnown, this.frame);
  }

  /**
   * Runs the next frame with the local player's input, which is applied
   * after the input delay. It runs frames again first if the other
   * player's input shows a guess was wrong. It returns false if it had to
   * wait, instead of running a frame: for the other player's input, when
   * it's later than the session will roll back, or for the other player
   * to catch up. It throws if the connection's ended, or a DesyncError if
   * the games stop matching.
   */
  update(input: number): boolean {
    this.receive();

    let ran = false;
    if (this.frame - this.remoteKnown >= this.maxRollback) {
      // the other player is too far behind to guess their input
      this.counts.waits++;
    } else if (this.shouldSkip()) {
      this.counts.skips++;
    } else {
      this.inputs[this.player][this.localKnown % HISTORY_SIZE] = input;
      this.localKnown++;

      if (this.rollbackTo >= 0) {
        this.rollBack(this.rollbackTo);
        this.rollbackTo = -1;
      }
      this.run(false);
      this.updateChecksum();
      ran = true;
    }

    this.send();
    if (this.desynced) {
      throw new DesyncError();
    }
    return ran;
  }

  /**
   * Whether this update should be skipped to let the other player catch
   * up. Each player is ahead of the other by about half the latency, from
   * their own point of view. When one is further ahead than the other,
   * they skip an update now and then until it evens out.
   */
  private shouldSkip(): boolean {
    const advantage = this.frame - this.remoteFrame;
    if (advantage - this.remoteAdvantage >= 2 && !this.skippedLast) {
      this.skippedLast = true;
      return true;
    }
    this.skippedLast = false;
    return false;
  }

  /** Runs the next frame, after saving the state before it. */
  private run(headless: boolean): void {
    this.game.saveState(this.frame % STATE_SLOTS);
    const inputs: [number, number] = [0, 0];
    inputs[this.player] = this.inputs[this.player][this.frame % HISTORY_SIZE];
    inputs[1 - this.player] = this.remoteInput(this.frame);
    this.game.runFrame(inputs, headless);
    this.frame++;
  }

  /**
   * The other player's input for a frame, or a guess that it's the same
   * as their last known input, which is remembered to check when the real
   * input arrives.
   */
  private remoteInput(frame: number): number {
    const remote = 1 - this.player;
    if (frame < this.remoteKnown) {
      return this.inputs[remote][frame % HISTORY_SIZE];
    }
    const guess = this.remoteKnown > 0 ? this.inputs[remote][(this.remoteKnown - 1) % HISTORY_SIZE] : 0;
    this.guesses[frame % HISTORY_SIZE] = guess;
    return guess;
  }

  /** Loads the state from before a frame, and runs the frames since then again, headless. */
  private rollBack(frame: number): void {
    const frames = this.frame - frame;
    this.counts.rollbacks++;
    this.counts.rolledBackFrames += frames;
    this.counts.lastRollback = frames;

    this.game.loadState(frame % STATE_SLOTS);
    const end = this.frame;
    this.frame = frame;
    while (this.frame < end) {
      this.run(true);
    }
  }

  /** Handles the packets that have arrived. When the other player's input shows a guess was wrong, it marks the frame to run again from. */
  private receive(): void {
    for (let data = this.transport.receive(); data; data = this.transport.receive()) {
      const packet = decodePacket(data, this.inputBytes);
      if (!packet) {
        continue; // not from a session, or garbled
      }

      // inputs past the ones we know, as long as they continue from them
      const remote = 1 - this.player;
      packet.inputs.forEach((input, i) => {
        const frame = packet.firstFrame + i;
        if (frame !== this.remoteKnown || frame - this.frame >= HISTORY_SIZE - this.maxRollback) {
          return;
        }
        this.inputs[remote][frame % HISTORY_SIZE] = input;
        this.remoteKnown++;
        const wrong = frame < this.frame && input !== this.guesses[frame % HISTORY_SIZE];
        if (wrong && (this.rollbackTo < 0 || frame < this.rollbackTo)) {
          this.rollbackTo = frame;
        }
      });

      this.remoteAcked = Math.max(this.remoteAcked, packet.ack);
      if (packet.frame > this.remoteFrame) {
        this.remoteFrame = packet.frame;
        this.remoteAdvantage = packet.advantage;
      }
      if (packet.checksum.frame >= 0) {
        this.remoteChecksums[packet.checksum.frame % HISTORY_SIZE] = packet.checksum;
        this.compareChecksums(packet.checksum.frame);
      }
    }
  }

  /**
   * Works out a checksum of the state at the start of every
   * CHECKSUM_INTERVAL frames, once both players' inputs before it are
   * known, so it won't change, and compares it to the other player's.
   */
  private updateChecksum(): void {
    const frame = this.nextChecksum;
    if (frame > this.remoteKnown || frame >= this.frame) {
      return;
    }
    this.latestChecksum = { frame, value: this.game.checksum(frame % STATE_SLOTS) };
    this.localChecksums[frame % HISTORY_SIZE] = this.latestChecksum;
    this.compareChecksums(frame);
    this.nextChecksum += CHECKSUM_INTERVAL;
  }

  /** Compares our checksum for a frame with the other player's, once both are known. */
  private compareChecksums(frame: number): void {
    const local = this.localChecksums[frame % HISTORY_SIZE];
    const remote = this.remoteChecksums[frame % HISTORY_SIZE];
    if (local.frame === frame && remote.frame === frame && local.value !== remote.value) {
      this.desynced = true;
    }
  }

  /** Sends the other player all our inputs they haven't acknowledged yet, along with what they need to stay in sync. */
  private send(): void {
    const first = this.remoteAcked;
    const count = Math.min(this.localKnown - first, MAX_INPUTS_PER_PACKET);
    const inputs = [];
    for (let i = 0; i < count; i++) {
      inputs.push(this.inputs[this.player][(first + i) % HISTORY_SIZE]);
    }
    const packet = {
      firstFrame: first,
      inputs,
      ack: this.remoteKnown,
      frame: this.frame,
      advantage: this.frame - this.remoteFrame,
      checksum: this.latestChecksum,
    };
    this.transport.send(encodePacket(packet, this.inputBytes));
  }
}
