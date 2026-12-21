// The Bridge voice's cloud ears (bridge-voice.js): ElevenLabs' realtime
// speech-to-text (Scribe v2 Realtime), streamed straight from the
// browser on a single-use token the server mints (bridge_ears.go), so
// the API key stays on the server. Tried first; without a token (no key
// on this server, or the service refused) the voice goes on to the
// local recognizer, then Web Speech.
//
// Same callbacks as TwLocalEars (bridge-voice-local.js): partial text
// while the player speaks, committed text once they pause. The service's
// VAD commits after a short silence; the voice joins fragments itself,
// so the silence is kept short.
(function () {
	"use strict";

	const TOKEN_URL = "/account/bridge/ears-token";
	const RATES = [8000, 16000, 22050, 24000, 44100, 48000];
	const SILENCE_SECS = 0.4;
	// A session that dies this soon, or on one of FATAL, means the
	// service won't work for us: stop asking for the rest of the page.
	const QUICK_DROP_MS = 10000;
	const FATAL = new Set(["auth_error", "quota_exceeded", "unaccepted_terms", "rate_limited"]);
	// Game words to bias recognition toward (the API takes up to 100
	// terms, 1000 characters). From spike/voice-local/sherpa/asr.py.
	const KEYTERMS = [
		"StarDock", "SSM", "SST", "FedSpace", "FedComm", "Terra", "Alpha Centauri", "Rylos",
		"Ferrengi", "Cabal", "holds", "fighters", "shields", "etherprobe", "holographic scanner",
		"holo scan", "density scanner", "density scan", "warp", "transwarp", "twarp", "sector",
		"port", "trade", "pair trade", "haggle", "steal", "fuel ore", "organics", "equipment",
		"colonists", "jettison", "explore", "engage", "stop", "press V", "escape pod",
		"genesis torpedo", "photon missile", "armid mines", "limpet mines", "corbomite",
		"cloaking device", "citadel", "planet", "Imperial StarShip", "mine disruptor",
		"atomic detonator", "psychic probe", "quasar cannon", "computer", "mute", "unmute",
	];

	let broken = false;
	let stash = null; // {token, url} from the last probe, used by the next open

	function csrf() {
		const el = typeof document !== "undefined" && document.querySelector("[data-csrf]");
		return el ? el.dataset.csrf || "" : "";
	}

	function mint() {
		if (broken || typeof fetch === "undefined" || typeof AudioWorkletNode === "undefined") return Promise.resolve(null);
		return fetch(TOKEN_URL, { method: "POST", headers: { "X-CSRF-Token": csrf() }, cache: "no-store" })
			.then((r) => (r.status === 200 ? r.json() : null))
			.then((t) => (t && t.token && t.url ? t : null))
			.catch(() => null);
	}

	// probe resolves true if a token was minted; open() spends it.
	function probe() {
		return mint().then((t) => { stash = t; return !!t; });
	}

	function wsURL(t, rate) {
		const q = new URLSearchParams({
			model_id: "scribe_v2_realtime", token: t.token, audio_format: `pcm_${rate}`,
			language_code: "en", commit_strategy: "vad", vad_silence_threshold_secs: String(SILENCE_SECS),
			// Zero retention: applied on plans that allow it; otherwise the
			// service warns and logs the session as usual.
			enable_logging: "false",
		});
		KEYTERMS.forEach((k) => q.append("keyterms", k));
		return `${t.url}?${q}`;
	}

	// pcm16 turns float samples into base64 little-endian 16-bit PCM.
	function pcm16(buf) {
		const out = new Int16Array(buf.length);
		for (let i = 0; i < buf.length; i++) {
			const s = Math.max(-1, Math.min(1, buf[i]));
			out[i] = s < 0 ? s * 0x8000 : s * 0x7fff;
		}
		const bytes = new Uint8Array(out.buffer);
		let bin = "";
		for (let i = 0; i < bytes.length; i += 0x8000) bin += String.fromCharCode.apply(null, bytes.subarray(i, i + 0x8000));
		return btoa(bin);
	}

	class TwCloudEars {
		constructor(opts) {
			this.opts = opts;
			this.closed = false;
			this.ws = this.stream = this.ctx = null;
			this.seg = 0;
			this.opened = 0;
		}

		async open() {
			const t = stash || await mint();
			stash = null;
			if (!t) { this.opts.onDown(); return; }
			const stream = await navigator.mediaDevices.getUserMedia({
				audio: { echoCancellation: true, noiseSuppression: true, autoGainControl: true, channelCount: 1 },
			}).catch((err) => {
				if (!this.closed) this.opts.onDenied(err);
				return null;
			});
			if (!stream) return;
			if (this.closed) { stream.getTracks().forEach((tr) => tr.stop()); return; }
			this.stream = stream;
			const AC = window.AudioContext || window.webkitAudioContext;
			let ctx = new AC();
			if (!RATES.includes(ctx.sampleRate)) { ctx.close().catch(() => {}); ctx = new AC({ sampleRate: 16000 }); }
			this.ctx = ctx;
			if (ctx.state === "suspended") ctx.resume().catch(() => {});
			await ctx.audioWorklet.addModule("/static/bridge-voice-pcm.js");
			if (this.closed) return;
			const rate = ctx.sampleRate;
			const ws = new WebSocket(wsURL(t, rate));
			this.ws = ws;
			this.opened = Date.now();
			ws.onmessage = (ev) => this._message(ev.data);
			ws.onclose = () => {
				if (Date.now() - this.opened < QUICK_DROP_MS) broken = true;
				if (!this.closed) this.opts.onDown();
			};
			const node = new AudioWorkletNode(ctx, "tw-pcm-tap");
			const ms = 1000 * Math.round(rate * 0.04) / rate;
			node.port.onmessage = (ev) => {
				const buf = ev.data;
				this.opts.onFrame(buf, ms);
				if (ws.readyState !== 1) return;
				ws.send(JSON.stringify({ message_type: "input_audio_chunk", audio_base_64: pcm16(buf), commit: false, sample_rate: rate }));
			};
			ctx.createMediaStreamSource(stream).connect(node);
		}

		_message(data) {
			let m;
			try { m = JSON.parse(data); } catch { return; }
			const type = m.message_type;
			if (type === "partial_transcript") {
				this.opts.onPartial(this.seg, m.text || "");
			} else if (type === "committed_transcript") {
				this.opts.onFinal(this.seg++, m.text || "");
			} else if (m.error) {
				if (FATAL.has(type)) broken = true;
				if (typeof console !== "undefined") console.warn("bridge voice: speech service", type, m.error);
			}
		}

		close() {
			this.closed = true;
			if (this.ws) { this.ws.onclose = null; try { this.ws.close(); } catch { /* gone */ } }
			if (this.stream) this.stream.getTracks().forEach((tr) => tr.stop());
			if (this.ctx) this.ctx.close().catch(() => {});
			this.ws = this.stream = this.ctx = null;
		}
	}

	TwCloudEars.probe = probe;
	// again: whether to try the service once more after a session ends
	// (it closes them after an hour).
	TwCloudEars.again = () => !broken;
	window.TwCloudEars = TwCloudEars;
})();
