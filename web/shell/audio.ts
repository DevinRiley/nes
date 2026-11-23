// Plays the emulator's sound. The AudioContext runs at the emulator's own
// rate, so the browser converts it to the sound card's, and the samples go
// to an AudioWorklet, on the audio thread, which plays them as they come.
//
// The amount queued is what keeps the emulator in time: the clock runs
// frames to keep it near a target, so the sound neither runs out nor lags.

export class AudioOutput {
  /** Stereo samples sent to the worklet, and played by it, as of its last report */
  private sent = 0;
  private played = 0;
  /** When the worklet last reported, in the context's time */
  private reportedAt = 0;

  private constructor(
    private readonly context: AudioContext,
    private readonly node: AudioWorkletNode,
  ) {
    node.port.onmessage = (event: MessageEvent<number>) => {
      this.played = event.data;
      this.reportedAt = context.currentTime;
    };
  }

  /** Starts the sound, at the emulator's sample rate. */
  static async start(sampleRate: number): Promise<AudioOutput> {
    const context = new AudioContext({ sampleRate, latencyHint: "interactive" });
    await context.audioWorklet.addModule(new URL("./audio-worklet.js", import.meta.url));
    const node = new AudioWorkletNode(context, "emulator-output", { outputChannelCount: [2] });
    node.connect(context.destination);
    return new AudioOutput(context, node);
  }

  /**
   * Whether sound is playing. Browsers only start it after the person
   * using the page has clicked or pressed a key.
   */
  get running(): boolean {
    return this.context.state === "running";
  }

  /** Tries starting the sound, as browsers allow in response to a click or key press. */
  resume(): void {
    void this.context.resume();
  }

  /** Seconds of sound sent but not yet played. */
  get queued(): number {
    const rate = this.context.sampleRate;
    // the worklet plays steadily between its reports
    const playedSince = (this.context.currentTime - this.reportedAt) * rate;
    const queued = this.sent - this.played - playedSince;
    return Math.max(0, queued) / rate;
  }

  /** Sends stereo 16-bit samples, left then right, to play next. */
  play(samples: Int16Array): void {
    if (samples.length === 0) {
      return;
    }
    const floats = new Float32Array(samples.length);
    for (let i = 0; i < samples.length; i++) {
      floats[i] = samples[i] / 32768;
    }
    this.node.port.postMessage(floats, [floats.buffer]);
    this.sent += samples.length / 2;
  }
}
