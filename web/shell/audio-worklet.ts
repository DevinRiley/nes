// Runs on the browser's audio thread, playing the samples the page sends
// it. It's built as a separate file, as the browser loads it into the
// audio thread by URL.
//
// The page sends interleaved stereo samples, and the worklet tells it how
// many it has played, so the page can keep the right amount queued.

// The audio thread's globals, which TypeScript's DOM types don't include
declare abstract class AudioWorkletProcessor {
  readonly port: MessagePort;
  abstract process(inputs: Float32Array[][], outputs: Float32Array[][]): boolean;
}
declare function registerProcessor(name: string, processor: new () => AudioWorkletProcessor): void;

/** How often to tell the page how many samples have played, in 128 sample blocks */
const REPORT_EVERY = 4;

class Output extends AudioWorkletProcessor {
  /** Chunks of interleaved stereo samples, in the order they arrived */
  private readonly chunks: Float32Array[] = [];
  /** How far into the first chunk playing has got */
  private offset = 0;
  /** Stereo samples played since the start */
  private played = 0;
  private blocks = 0;

  constructor() {
    super();
    this.port.onmessage = (event: MessageEvent<Float32Array>) => this.chunks.push(event.data);
  }

  process(_inputs: Float32Array[][], outputs: Float32Array[][]): boolean {
    const [left, right] = outputs[0];
    for (let i = 0; i < left.length; i++) {
      const chunk = this.chunks[0];
      if (!chunk) {
        // ran out: silence, until more arrives
        left[i] = 0;
        if (right) right[i] = 0;
        continue;
      }
      left[i] = chunk[this.offset];
      if (right) right[i] = chunk[this.offset + 1];
      this.offset += 2;
      this.played++;
      if (this.offset >= chunk.length) {
        this.chunks.shift();
        this.offset = 0;
      }
    }

    if (++this.blocks % REPORT_EVERY === 0) {
      this.port.postMessage(this.played);
    }
    return true;
  }
}

registerProcessor("emulator-output", Output);
