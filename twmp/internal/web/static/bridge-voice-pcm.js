// AudioWorklet for the local recognizer (bridge-voice-local.js): batches
// the mic's samples into ~40 ms frames and posts them to the page, which
// sends them on to the WebSocket. Mono, at the context's own rate.
class TwPcmTap extends AudioWorkletProcessor {
	constructor() {
		super();
		this.frame = Math.round(sampleRate * 0.04);
		this.buf = new Float32Array(this.frame);
		this.n = 0;
	}

	process(inputs) {
		const ch = inputs[0] && inputs[0][0];
		if (!ch) return true;
		for (let i = 0; i < ch.length; i++) {
			this.buf[this.n++] = ch[i];
			if (this.n === this.frame) {
				this.port.postMessage(this.buf, [this.buf.buffer]);
				this.buf = new Float32Array(this.frame);
				this.n = 0;
			}
		}
		return true;
	}
}

registerProcessor("tw-pcm-tap", TwPcmTap);
