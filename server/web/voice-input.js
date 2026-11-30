class VoiceInputProcessor extends AudioWorkletProcessor {
  constructor() {
    super();
    this.width = sampleRate / 16000;
    this.active = false;
    this.reset();
    this.port.onmessage = ({ data }) => {
      if (this.active !== data) {
        this.active = data;
        this.reset();
      }
    };
  }

  reset() {
    this.frame = new DataView(new ArrayBuffer(640));
    this.offset = 0;
    this.needed = this.width;
    this.sum = 0;
  }

  process(inputs) {
    const mono = inputs[0]?.[0];
    if (!this.active || !mono) return true;
    for (const sample of mono) {
      let available = 1;
      while (available > 1e-9) {
        const take = Math.min(available, this.needed);
        this.sum += sample * take;
        this.needed -= take;
        available -= take;
        if (this.needed > 1e-9) continue;
        const value = Math.max(-1, Math.min(1, this.sum / this.width));
        this.frame.setInt16(this.offset, value * (value < 0 ? 32768 : 32767), true);
        this.offset += 2;
        this.sum = 0;
        this.needed = this.width;
        if (this.offset === this.frame.byteLength) {
          this.port.postMessage(this.frame.buffer, [this.frame.buffer]);
          this.frame = new DataView(new ArrayBuffer(640));
          this.offset = 0;
        }
      }
    }
    return true;
  }
}

registerProcessor('studyhub-voice-input', VoiceInputProcessor);
