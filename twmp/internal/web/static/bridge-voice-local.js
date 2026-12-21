// A local streaming recognizer for the Bridge voice (bridge-voice.js):
// sherpa-onnx on this machine (spike/voice-local, ws://127.0.0.1:8793).
// When it answers, the voice uses it instead of the browser's Web Speech.
// The mic goes through an AudioWorklet (bridge-voice-pcm.js) as float32
// PCM; the server sends back partial text while the player speaks and a
// final once they pause. Nothing leaves the machine.
(function () {
	"use strict";

	const URL_BASE = "ws://127.0.0.1:8793";
	const PROBE_URL = "http://127.0.0.1:8793/models";
	const PROBE_MS = 600;

	// probe resolves true if the local recognizer is up. A fetch, not a
	// WebSocket, so a closed port fails fast and quietly.
	function probe() {
		if (typeof fetch === "undefined" || typeof AudioWorkletNode === "undefined") return Promise.resolve(false);
		const ctl = typeof AbortController !== "undefined" ? new AbortController() : null;
		const t = setTimeout(() => ctl && ctl.abort(), PROBE_MS);
		return fetch(PROBE_URL, { signal: ctl && ctl.signal, cache: "no-store" })
			.then((r) => r.ok)
			.catch(() => false)
			.finally(() => clearTimeout(t));
	}

	// TwLocalEars streams the mic to the recognizer until close().
	// opts: onPartial(seg, text), onFinal(seg, text), onFrame(samples, ms),
	// onDown() when the socket drops, onDenied() when the mic is refused.
	class TwLocalEars {
		constructor(opts) {
			this.opts = opts;
			this.closed = false;
			this.ws = null;
			this.stream = null;
			this.ctx = null;
		}

		async open() {
			const stream = await navigator.mediaDevices.getUserMedia({
				audio: { echoCancellation: true, noiseSuppression: true, autoGainControl: true, channelCount: 1 },
			}).catch((err) => {
				if (!this.closed) this.opts.onDenied(err);
				return null;
			});
			if (!stream) return;
			if (this.closed) { stream.getTracks().forEach((t) => t.stop()); return; }
			this.stream = stream;
			const AC = window.AudioContext || window.webkitAudioContext;
			const ctx = new AC();
			this.ctx = ctx;
			if (ctx.state === "suspended") ctx.resume().catch(() => {});
			await ctx.audioWorklet.addModule("/static/bridge-voice-pcm.js");
			if (this.closed) return;
			const ws = new WebSocket(`${URL_BASE}/?sr=${ctx.sampleRate}`);
			ws.binaryType = "arraybuffer";
			this.ws = ws;
			ws.onmessage = (ev) => this._message(ev.data);
			ws.onclose = () => { if (!this.closed) this.opts.onDown(); };
			const node = new AudioWorkletNode(ctx, "tw-pcm-tap");
			const ms = 1000 * Math.round(ctx.sampleRate * 0.04) / ctx.sampleRate;
			node.port.onmessage = (ev) => {
				const buf = ev.data;
				this.opts.onFrame(buf, ms);
				if (ws.readyState === 1) ws.send(buf.buffer);
			};
			ctx.createMediaStreamSource(stream).connect(node);
		}

		_message(data) {
			let m;
			try { m = JSON.parse(data); } catch { return; }
			if (m.type === "partial") this.opts.onPartial(m.seg, m.text || "");
			else if (m.type === "final") this.opts.onFinal(m.seg, m.text || "");
		}

		close() {
			this.closed = true;
			if (this.ws) { this.ws.onclose = null; try { this.ws.close(); } catch { /* gone */ } }
			if (this.stream) this.stream.getTracks().forEach((t) => t.stop());
			if (this.ctx) this.ctx.close().catch(() => {});
			this.ws = this.stream = this.ctx = null;
		}
	}

	TwLocalEars.probe = probe;
	window.TwLocalEars = TwLocalEars;
})();
