// Connects the players directly, peer to peer, with WebRTC, once a game's
// started through the relay, and sends their packets that way, which is
// faster: they don't go through the server, and a lost packet doesn't hold
// up the ones after it, as it does over the relay's WebSocket. The relay
// carries the WebRTC offer, answer, and network addresses between them,
// as packets the session ignores, and it's still how the players' packets
// go while the direct connection isn't working, or if it never does, like
// when a player's network won't allow it, or the other player is the Go
// player, which doesn't speak WebRTC.

import type { Transport } from "./session.js";

/** What carries the packets until the direct connection's working */
export interface Link extends Transport {
  /** Sends a message that mustn't be dropped, as send's packets can be */
  post(message: Uint8Array<ArrayBuffer>): void;
  close(): void;
}

/** Marks the relay's packets that set up the direct connection, which the session ignores, as its packets start with their version, 1 or 2. */
const SIGNAL = "W".charCodeAt(0);

/** Packets waiting to be received, beyond which more are dropped */
const MAX_QUEUED_PACKETS = 256;
/** Packets waiting to be sent, in bytes, beyond which more are dropped */
const MAX_BUFFERED = 16 * 1024;

/** What the players send each other to connect */
interface Signal {
  description?: RTCSessionDescriptionInit;
  candidate?: RTCIceCandidateInit;
}

export class DirectTransport implements Transport {
  private readonly peer: RTCPeerConnection | undefined;
  private readonly channel: RTCDataChannel | undefined;
  private readonly inbox: Uint8Array[] = [];
  /** Network addresses that arrived before the other player's description, to add after it */
  private readonly early: RTCIceCandidateInit[] = [];
  private connected = false;

  /**
   * Starts connecting directly. Player 1 makes the offer, and player 2
   * answers it. Without WebRTC, it just uses the link.
   */
  constructor(
    private readonly link: Link,
    player: 0 | 1,
    configuration: RTCConfiguration,
  ) {
    if (typeof RTCPeerConnection === "undefined") {
      return;
    }
    this.peer = new RTCPeerConnection(configuration);
    // made the same on both sides, as it's negotiated: unordered, and never resent, like UDP, which the session copes with
    this.channel = this.peer.createDataChannel("netplay", { negotiated: true, id: 0, ordered: false, maxRetransmits: 0 });
    this.channel.binaryType = "arraybuffer";
    this.channel.onmessage = (event) => {
      if (this.inbox.length < MAX_QUEUED_PACKETS && event.data instanceof ArrayBuffer) {
        this.inbox.push(new Uint8Array(event.data));
      }
    };
    this.channel.onopen = this.channel.onclose = () => this.check();
    // while the connection's interrupted, the relay carries the packets
    this.peer.onconnectionstatechange = () => this.check();
    this.peer.onicecandidate = (event) => {
      if (event.candidate) {
        this.signal({ candidate: event.candidate.toJSON() });
      }
    };
    if (player === 0) {
      void this.offer();
    }
  }

  /** Whether the packets are going directly */
  get direct(): boolean {
    return this.connected;
  }

  send(packet: Uint8Array<ArrayBuffer>): void {
    if (this.connected && this.channel!.bufferedAmount < MAX_BUFFERED) {
      try {
        this.channel!.send(packet);
        return;
      } catch {
        // it's closing: the relay carries it
      }
    }
    this.link.send(packet);
  }

  receive(): Uint8Array | undefined {
    const direct = this.inbox.shift();
    if (direct) {
      return direct;
    }
    for (let packet = this.link.receive(); packet; packet = this.link.receive()) {
      if (packet[0] !== SIGNAL) {
        return packet;
      }
      void this.handle(packet);
    }
    return undefined;
  }

  close(): void {
    this.peer?.close();
    this.link.close();
  }

  private check(): void {
    this.connected = this.channel?.readyState === "open" && this.peer?.connectionState === "connected";
  }

  private async offer(): Promise<void> {
    try {
      await this.peer!.setLocalDescription();
      this.signal({ description: this.peer!.localDescription!.toJSON() });
    } catch (err) {
      console.warn("Couldn't start connecting directly:", err);
    }
  }

  /** Handles a signal from the other player: their offer, which is answered, their answer, or one of their addresses. */
  private async handle(packet: Uint8Array): Promise<void> {
    if (!this.peer) {
      return;
    }
    try {
      const signal = JSON.parse(new TextDecoder().decode(packet.subarray(1))) as Signal;
      if (signal.description) {
        await this.peer.setRemoteDescription(signal.description);
        if (signal.description.type === "offer") {
          await this.peer.setLocalDescription();
          this.signal({ description: this.peer.localDescription!.toJSON() });
        }
        for (const candidate of this.early.splice(0)) {
          await this.peer.addIceCandidate(candidate);
        }
      } else if (signal.candidate) {
        if (this.peer.remoteDescription) {
          await this.peer.addIceCandidate(signal.candidate);
        } else {
          this.early.push(signal.candidate);
        }
      }
    } catch (err) {
      console.warn("Couldn't connect directly:", err);
    }
  }

  private signal(signal: Signal): void {
    const json = new TextEncoder().encode(JSON.stringify(signal));
    const packet = new Uint8Array(1 + json.length);
    packet[0] = SIGNAL;
    packet.set(json, 1);
    // a lost signal would leave them waiting for it, and never connected
    try {
      this.link.post(packet);
    } catch {
      // the relay's gone, and the game with it
    }
  }
}
