// The Go netplay package's tests (netplay/netplay_test.go), ported: two
// players on a simulated network, with latency, jitter, and lost packets,
// whose games have to go through the same states.

import assert from "node:assert/strict";
import { test } from "node:test";
import { DesyncError, type Game, type Options, Session, STATE_SLOTS, type Transport } from "./session.js";

/** A seeded random number generator, mulberry32, so the tests are repeatable. */
function random(seed: number): () => number {
  return () => {
    seed = (seed + 0x6d2b79f5) | 0;
    let t = Math.imul(seed ^ (seed >>> 15), 1 | seed);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

/** A game whose state is a hash of all the inputs so far, so any difference in inputs, or their order, changes it. */
class FakeGame implements Game {
  state = 0;
  frame = 0;
  slots = Array.from({ length: STATE_SLOTS }, () => ({ state: 0, frame: 0 }));
  /** The state after each frame, the last time it was run */
  history = new Map<number, number>();
  /** Makes the game stop being deterministic at a frame */
  breakAt = -1;

  runFrame(inputs: [number, number]): void {
    this.state = (Math.imul((this.state ^ (inputs[0] << 16) ^ inputs[1]) >>> 0, 16777619) + 1) >>> 0;
    if (this.frame === this.breakAt) {
      this.state++;
    }
    this.history.set(this.frame, this.state);
    this.frame++;
  }
  saveState(slot: number): void {
    this.slots[slot] = { state: this.state, frame: this.frame };
  }
  loadState(slot: number): void {
    ({ state: this.state, frame: this.frame } = this.slots[slot]);
  }
  checksum(slot: number): number {
    return this.slots[slot].state;
  }
}

/** Passes packets between two players, delivering them some ticks after they're sent, give or take some jitter, which reorders them, and losing some. */
class Network {
  tick = 0;
  queues: { tick: number; packet: Uint8Array }[][] = [[], []];
  random = random(1);

  constructor(
    private readonly latency: number,
    private readonly jitter: number,
    private readonly loss: number,
  ) {}

  endpoint(player: 0 | 1): Transport {
    return {
      send: (packet) => {
        if (this.random() < this.loss) {
          return;
        }
        const jitter = this.jitter > 0 ? Math.floor(this.random() * (2 * this.jitter + 1)) - this.jitter : 0;
        this.queues[1 - player].push({ tick: this.tick + this.latency + jitter, packet: packet.slice() });
      },
      receive: () => {
        const queue = this.queues[player];
        const i = queue.findIndex((d) => d.tick <= this.tick);
        return i < 0 ? undefined : queue.splice(i, 1)[0].packet;
      },
    };
  }
}

/** One side of a test game, whose input changes every few frames, like a person pressing buttons. */
class Player {
  game = new FakeGame();
  session: Session;
  input = 0;
  joinAt = 0;
  random: () => number;

  constructor(network: Network, player: 0 | 1, options: Omit<Options, "player">) {
    this.session = new Session(this.game, network.endpoint(player), { ...options, player });
    this.random = random(player + 2);
  }

  update(tick: number): void {
    if (tick < this.joinAt) {
      return;
    }
    if (Math.floor(this.random() * 8) === 0) {
      this.input = Math.floor(this.random() * 0x10000);
    }
    this.session.update(this.input);
  }
}

class Match {
  network: Network;
  players: [Player, Player];

  constructor(latency: number, jitter: number, loss: number, options: Partial<Omit<Options, "player">> = {}) {
    this.network = new Network(latency, jitter, loss);
    const full = { inputDelay: 0, inputBytes: 2 as const, ...options };
    this.players = [new Player(this.network, 0, full), new Player(this.network, 1, full)];
  }

  /** Plays for some ticks, where every tick both players update, then stops pressing buttons and plays on until both know all the inputs. */
  play(ticks: number): void {
    for (let tick = 0; tick < ticks + 200; tick++) {
      for (const player of this.players) {
        if (tick === ticks) {
          player.random = () => 0.5;
        }
        player.update(tick);
      }
      this.network.tick++;
    }
  }

  /** Checks that both players' games went through the same states, for every frame they both know all the inputs for. */
  expectAgreement(): void {
    const [a, b] = this.players;
    const confirmed = Math.min(a.session.confirmed, b.session.confirmed);
    assert.ok(confirmed >= 100, `only ${confirmed} frames were confirmed`);
    for (let frame = 0; frame < confirmed; frame++) {
      assert.equal(a.game.history.get(frame), b.game.history.get(frame), `the players' games differ at frame ${frame}`);
    }
  }
}

for (const [name, latency, jitter, loss, inputDelay, rollbacks] of [
  // with no input delay, the player who updates first has to guess
  ["no latency or input delay", 0, 0, 0, 0, true],
  ["no latency", 0, 0, 0, 1, false],
  ["latency hidden by input delay", 2, 0, 0, 2, false],
  ["latency", 4, 0, 0, 1, true],
  ["jitter and loss", 4, 3, 0.2, 1, true],
  ["terrible network", 6, 5, 0.5, 2, true],
] as const) {
  test(`players agree: ${name}`, () => {
    const match = new Match(latency, jitter, loss, { inputDelay });
    match.play(1000);
    match.expectAgreement();
    for (const player of match.players) {
      assert.ok(player.session.stats.frame >= 900, `a player only got to frame ${player.session.stats.frame}`);
    }
    const total = match.players[0].session.stats.rollbacks + match.players[1].session.stats.rollbacks;
    assert.equal(total > 0, rollbacks, `the players rolled back ${total} times`);
  });
}

test("rollbacks are limited", () => {
  // latency longer than the most frames the session will roll back
  const match = new Match(12, 0, 0, { inputDelay: 1, maxRollback: 5 });
  let most = 0;
  for (let tick = 0; tick < 500; tick++) {
    for (const player of match.players) {
      player.update(tick);
      most = Math.max(most, player.session.stats.lastRollback);
    }
    match.network.tick++;
  }
  match.expectAgreement();
  assert.ok(most <= 5, `rolled back too far: ${most}`);
  assert.ok(match.players[0].session.stats.waits > 0, "the players should have had to wait for each other");
});

test("rollbacks while waiting", () => {
  // a player's update can learn a guess was wrong, but still have to wait,
  // and the rollback has to happen on the next update instead
  for (let seed = 1; seed <= 20; seed++) {
    const match = new Match(6, 6, 0.4, { inputDelay: 0, maxRollback: 3 });
    match.network.random = random(seed);
    match.play(600);
    match.expectAgreement();
  }
});

test("a late player catches up", () => {
  const match = new Match(3, 1, 0, { inputDelay: 2 });
  match.players[1].joinAt = 40;
  match.play(1000);
  match.expectAgreement();
  const [a, b] = match.players.map((p) => p.session.stats.frame);
  assert.ok(Math.abs(a - b) <= 4, `the players should end up on about the same frame, got ${a} and ${b}`);
  assert.ok(match.players[0].session.stats.waits > 0, "player 1 should have waited for player 2");
});

test("a desync is detected", () => {
  const match = new Match(2, 0, 0, { inputDelay: 1 });
  match.players[1].game.breakAt = 200;
  assert.throws(() => {
    for (let tick = 0; tick < 1000; tick++) {
      for (const player of match.players) {
        player.update(tick);
      }
      match.network.tick++;
    }
  }, DesyncError);
});
