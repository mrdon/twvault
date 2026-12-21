// The bridge layout's ears (assist-bridge.js): always listening while the
// layout is up, through the browser's own speech recognition (Web
// Speech), with no DOM of its own. Most of what is heard goes on to the
// layout as finished utterances, for the classifier to sort out
// (docs/bridge.md, Addressing). A few phrases are spotted here instead,
// with no model call, because they must act at once or must not reach a
// model at all: stop, engage, and the voice's own mute and unmute.
//
// Stop and engage match only the whole utterance, after the politeness
// words and punctuation are stripped, as the open-source clones do: "stop
// at the next port" is an order, not a stop.
//
// The mic level comes from a second getUserMedia stream through an
// AnalyserNode, since Web Speech reports none.
//
// A streaming recognizer is used instead of Web Speech when one answers:
// ElevenLabs' (bridge-voice-cloud.js) when the server mints a token, else
// the local one (bridge-voice-local.js). Its partials take the interim
// path and its finals the final path; the level comes from its frames.
// Every transcript goes through TwBridgeFixup (bridge-voice-fixup.js).
(function () {
	"use strict";

	const STOP = ["stop", "stop it", "stop now", "cancel", "abort", "belay that",
		"never mind", "nevermind", "halt", "all stop"];
	const ENGAGE = ["engage", "make it so", "approve", "approved", "do it", "go", "execute",
		"continue", "proceed", "go ahead", "go for it", "run it", "punch it", "yes", "yeah",
		"yep", "sure", "ok", "okay", "let s go", "do that", "carry on"];
	// What the recognizer makes of a lone "engage": only taken as one
	// while a plan waits for approval.
	const ENGAGE_HEARD = ["which", "engaged", "in gauge", "and gage", "en gage", "gauge",
		"enrage", "in gage", "and gauge", "engage engage"];
	// The voice's own words. Checked before stop, so "stop listening"
	// mutes rather than stopping the errand (on a final transcript; see
	// fireOnInterim for the interim case).
	const COMMANDS = {
		"mute": "mute", "stop listening": "mute",
		"unmute": "unmute", "resume listening": "unmute", "start listening": "unmute",
	};
	// Words said around an order that change nothing about it. "computer"
	// is here so "computer, stop" is a stop; that it marks the utterance
	// as addressed is worked out from the original text (addressedText).
	const POLITE = new Set(["ok", "okay", "hey", "please", "computer"]);

	// Engage on an interim transcript would fire the plan on the "go" of
	// "go to sector 123" before the rest is heard; stop has the same flaw,
	// but a stop too many costs only a stopped errand, so only stop takes
	// the fast path. Engage waits for the final transcript (a fraction of
	// a second later in Chrome).
	const ENGAGE_ON_INTERIM = false;
	// How long a finished sentence waits for more words before it is
	// acted on, and how long when it ends mid-thought ("...and", "to").
	const HOLD_MS = 1200;
	const HOLD_OPEN_MS = 2500;
	const HOLD_SPEAKING_MS = 6000;
	const TRAILING = new Set(["and", "then", "to", "the", "a", "an", "of", "for", "with", "uh",
		"um", "so", "but", "or", "at", "in", "on", "some", "my", "go", "buy", "sell", "until", "till"]);

	const LEVEL_HZ = 30;
	const ATTACK_MS = 40; // the meter jumps up with the voice...
	const RELEASE_MS = 180; // ...and falls back gently, so it doesn't flicker
	const FLOOR_DB = -60; // quiet room: level 0
	const CEIL_DB = -10; // loud speech: level 1

	const RESTART_MS = 250; // after the browser ends a session on its own
	const BACKOFF_MAX_MS = 10000;
	// Errors that are only the browser giving up on silence or on our own
	// abort: restart promptly, they say nothing about the recognizer.
	const BENIGN = new Set(["no-speech", "aborted"]);
	const DENIED = new Set(["not-allowed", "service-not-allowed"]);

	// normalise is what phrases are matched on: lower case, punctuation
	// gone ("Stop!" is "stop", "don't" is "dont"), politeness words
	// stripped from either end, single spaces.
	function normalise(text) {
		const words = String(text || "").toLowerCase()
			.replace(/['\u2019]/g, "")
			.replace(/[^\p{L}\p{N}]+/gu, " ")
			.trim().split(" ").filter(Boolean);
		while (words.length && POLITE.has(words[0])) words.shift();
		while (words.length && POLITE.has(words[words.length - 1])) words.pop();
		return words.join(" ");
	}

	// Said around a stop without changing it: "oh fucking stop", "stop,
	// damn it". Only ever skipped when the rest is all stop words.
	const FILLER = new Set(["uh", "um", "oh", "no", "just", "fucking", "fuckin", "fuck", "damn",
		"dammit", "it", "shit", "god", "jesus", "wait", "hold", "on", "now"]);
	const STOP_SEQS = STOP.map((p) => p.split(" ")).sort((a, b) => b.length - a.length);

	// isStopPhrase: the whole utterance is stop phrases ("cancel cancel",
	// "stop stop stop", "belay that"), with fillers and expletives around
	// them allowed, and at least one real stop.
	function isStopPhrase(norm) {
		if (STOP.includes(norm)) return true;
		const w = norm.split(" ").filter(Boolean);
		let i = 0, hits = 0;
		while (i < w.length) {
			const seq = STOP_SEQS.find((q) => q.every((x, k) => w[i + k] === x));
			if (seq) { i += seq.length; hits++; } else if (FILLER.has(w[i])) i++; else return false;
		}
		return hits > 0;
	}
	// Words around an approval that don't change it: "engage you mother
	// fucker", "ok computer go", "yes please".
	const ENGAGE_FILLER = new Set([...FILLER, "you", "mother", "motherfucker", "fucker", "fuker",
		"please", "computer", "ok", "okay", "then", "already", "so", "alright", "right", "yes",
		"come", "lets", "let", "s", "the", "plan", "that"]);
	const ENGAGE_SEQS = [...ENGAGE, ...ENGAGE_HEARD].map((p) => p.split(" ")).sort((a, b) => b.length - a.length);

	// isEngagePhrase: the whole utterance is approvals (or a lone
	// mishearing of "engage"), with fillers and expletives around them.
	function isEngagePhrase(norm) {
		if (ENGAGE.includes(norm) || ENGAGE_HEARD.includes(norm)) return true;
		const w = norm.split(" ").filter(Boolean);
		let i = 0, hits = 0;
		while (i < w.length) {
			const seq = ENGAGE_SEQS.find((q) => q.every((x, k) => w[i + k] === x));
			if (seq) { i += seq.length; hits++; } else if (ENGAGE_FILLER.has(w[i])) i++; else return false;
		}
		return hits > 0;
	}
	// voiceCommand gives "mute", "unmute" or null for a normalised utterance.
	function voiceCommand(norm) { return COMMANDS[norm] || null; }

	// addressedText takes a leading "computer" (after an "ok" or "hey")
	// off the original words, keeping their case and punctuation for the
	// layout to show and the classifier to read. "Computer, explore a bit"
	// gives {text: "Explore a bit", addressed: true}.
	const LEADING = /^\s*(?:(?:ok|okay|hey)\b[\s,.!]*)*computer\b[\s,.:;!?-]*/i;
	function addressedText(raw) {
		const text = String(raw || "").trim();
		const m = LEADING.exec(text);
		if (!m) return { text, addressed: false };
		const rest = text.slice(m[0].length).trim();
		return { text: rest.charAt(0).toUpperCase() + rest.slice(1), addressed: true };
	}

	function fixup(text) {
		const f = typeof window !== "undefined" && window.TwBridgeFixup;
		return f ? f.fix(text) : String(text || "");
	}

	function speechCtor() {
		if (typeof window === "undefined") return null;
		return window.SpeechRecognition || window.webkitSpeechRecognition || null;
	}

	class TwBridgeVoice {
		constructor(opts) {
			const noop = () => {};
			this.opts = Object.assign({
				onState: noop, onLevel: noop, onInterim: noop, onUtterance: noop,
				onStop: noop, onEngage: noop, engageArmed: () => false,
			}, opts || {});
			this._state = "off";
			this._running = false; // between start() and stop()
			this._muted = false;
			this._rec = null;
			this._restartTimer = 0;
			this._failures = 0; // errors in a row, for the backoff
			this._fired = new Map(); // result index -> "stop" | "engage", this session
			this._gen = 0; // bumped by stop(), so a late getUserMedia is let go
			this._audio = null; // {stream, ctx, analyser, buf, timer, env}
			this._local = null; // TwLocalEars, when the local recognizer is in use
			this._env = 0; // the local engine's level envelope
		}

		get state() { return this._state; }

		start() {
			if (this._running) return;
			const w = typeof window !== "undefined" ? window : {};
			const engines = [w.TwCloudEars, w.TwLocalEars].filter(Boolean);
			this._running = true;
			const gen = this._gen;
			const next = (i) => {
				if (i >= engines.length) { this._running = false; this._startWebSpeech(); return; }
				engines[i].probe().then((up) => {
					if (gen !== this._gen || !this._running) return;
					if (up) { this._running = false; this._startLocal(engines[i]); } else next(i + 1);
				});
			};
			next(0);
		}

		_startWebSpeech() {
			const Ctor = speechCtor();
			if (!Ctor) { this._setState("unsupported"); return; }
			this._running = true;
			this._failures = 0;
			this._setState(this._muted ? "muted" : "listening");
			this._rec = this._makeRecognizer(Ctor);
			this._begin();
			this._startLevel();
		}

		// _startLocal listens through a streaming recognizer (Local: the
		// cloud or local ears). Its segment numbers stand in for Web
		// Speech's result indexes. If it goes away mid-game, the engines
		// are tried again when it allows (Local.again), else Web Speech.
		_startLocal(Local) {
			this._running = true;
			this._fired.clear();
			this._setState(this._muted ? "muted" : "listening");
			const ears = new Local({
				onPartial: (seg, t) => {
					if (this._local !== ears) return;
					const live = fixup(t).trim();
					if (this._muted) return;
					this.opts.onInterim(live);
					if (live) this._interim(seg, live);
				},
				onFinal: (seg, t) => {
					if (this._local !== ears) return;
					if (!this._muted) this.opts.onInterim("");
					this._final(seg, t);
				},
				onFrame: (buf, ms) => {
					this._env = envelope(this._env, this._muted ? 0 : levelOf(buf), ms);
					this.opts.onLevel(this._env);
				},
				onDown: () => {
					if (this._local !== ears) return;
					ears.close();
					this._local = null;
					this._running = false;
					if (Local.again && Local.again()) this.start(); else this._startWebSpeech();
				},
				onDenied: () => {
					if (this._local !== ears) return;
					this._local = null;
					this._running = false;
					this._setState("denied");
				},
			});
			this._local = ears;
			ears.open().catch(() => ears.opts.onDown());
		}

		stop() {
			this._dropHeld();
			this._gen++;
			this._running = false;
			clearTimeout(this._restartTimer);
			const rec = this._rec;
			this._rec = null;
			if (rec) {
				rec.onresult = rec.onerror = rec.onend = null;
				try { rec.abort(); } catch { /* already ended */ }
			}
			this._stopLevel();
			if (this._local) { this._local.close(); this._local = null; this.opts.onLevel(0); }
			this.opts.onInterim("");
			if (this._state !== "unsupported" && this._state !== "denied") this._setState("off");
		}

		// mute keeps the recognizer running, only deaf to all but unmute,
		// so the player can unmute by voice: a mic that were really off
		// couldn't hear "unmute". Nothing heard while muted leaves here.
		mute(on) {
			this._muted = !!on;
			if (!this._running) return;
			if (this._muted) this.opts.onInterim("");
			this._setState(this._muted ? "muted" : "listening");
		}

		_setState(s) {
			if (s === this._state) return;
			this._state = s;
			this.opts.onState(s);
		}

		_makeRecognizer(Ctor) {
			const rec = new Ctor();
			rec.continuous = true;
			rec.interimResults = true;
			rec.lang = "en-US";
			rec.maxAlternatives = 1;
			rec.onresult = (ev) => this._onResult(ev);
			rec.onerror = (ev) => this._onError(ev);
			rec.onend = () => this._onEnd();
			return rec;
		}

		_begin() {
			if (!this._running || !this._rec) return;
			// Result indexes start again at 0 in each session.
			this._fired.clear();
			try {
				this._rec.start();
			} catch (err) {
				// InvalidStateError: still running from before; its end
				// event will restart it. Anything else: try again later.
				if (!err || err.name !== "InvalidStateError") this._scheduleRestart(true);
			}
		}

		_onError(ev) {
			const code = ev && ev.error;
			if (DENIED.has(code)) {
				this._running = false;
				clearTimeout(this._restartTimer);
				this._stopLevel();
				this._setState("denied");
				return;
			}
			if (!BENIGN.has(code)) this._failures++;
		}

		// The browser ends a session on silence, on a network hiccup, or
		// after a minute or so regardless; we start another at once,
		// slower each time if it keeps failing, so a broken recognizer
		// doesn't spin.
		_onEnd() {
			if (!this._running) return;
			this._scheduleRestart(false);
		}

		_scheduleRestart(failed) {
			if (failed) this._failures++;
			clearTimeout(this._restartTimer);
			const delay = this._failures === 0 ? RESTART_MS
				: Math.min(BACKOFF_MAX_MS, RESTART_MS * 2 ** this._failures);
			this._restartTimer = setTimeout(() => this._begin(), delay);
		}

		// _onResult walks the results Web Speech has changed. Each final
		// result is one utterance; the results after it that aren't final
		// yet are the one being spoken now, shown live and checked for a
		// stop.
		_onResult(ev) {
			if (!this._rec) return;
			this._failures = 0; // it hears: whatever ailed it has passed
			const parts = [];
			let first = -1;
			for (let i = ev.resultIndex; i < ev.results.length; i++) {
				const r = ev.results[i];
				const t = r[0] ? r[0].transcript : "";
				if (r.isFinal) {
					this._final(i, t);
				} else {
					if (first < 0) first = i;
					parts.push(t);
				}
			}
			const live = fixup(parts.join("")).trim();
			if (this._muted) return;
			this.opts.onInterim(live);
			if (live) this._interim(first, live);
		}

		_interim(i, raw) {
			// Still talking: a held sentence waits for this one to finish
			// (with a fallback, in case its end is never heard).
			if (this._held) {
				clearTimeout(this._holdTimer);
				this._holdTimer = setTimeout(() => this._release(), HOLD_SPEAKING_MS);
			}
			if (this._fired.has(i)) return;
			const norm = normalise(raw);
			if (voiceCommand(norm)) return; // the final transcript acts on it
			if (isStopPhrase(norm)) {
				this._dropHeld();
				this._fired.set(i, "stop");
				this.opts.onStop();
			} else if (ENGAGE_ON_INTERIM && isEngagePhrase(norm) && this.opts.engageArmed()) {
				this._fired.set(i, "engage");
				this.opts.onEngage();
			}
		}

		_final(i, raw) {
			raw = fixup(raw);
			const fired = this._fired.get(i);
			this._fired.delete(i);
			const norm = normalise(raw);
			const cmd = voiceCommand(norm);
			if (this._muted) {
				if (cmd === "unmute") this.mute(false);
				return;
			}
			if (cmd) { this.mute(cmd === "mute"); return; }
			if (isStopPhrase(norm)) {
				this._dropHeld(); // "go to StarDock... no, stop": nothing goes out
				if (fired !== "stop") this.opts.onStop();
				return;
			}
			if (isEngagePhrase(norm) && this.opts.engageArmed()) {
				if (fired !== "engage") this.opts.onEngage();
				return;
			}
			// An interim stop that grew into more ("stop" -> "stop at the
			// next port") has stopped the errand already; the words are
			// still an order, so they go on like any other.
			this._hold(raw);
		}

		// _hold keeps a finished sentence a moment before acting on it: a
		// breath mid-order ("go to StarDock and... buy a scanner") ends the
		// recognizer's sentence, and the rest should join it, not be a
		// second order. Longer when the words so far end mid-thought.
		_hold(raw) {
			this._held = this._held ? this._held + " " + raw : raw;
			clearTimeout(this._holdTimer);
			const last = normalise(this._held).split(" ").pop();
			const wait = TRAILING.has(last) ? HOLD_OPEN_MS : HOLD_MS;
			this._holdTimer = setTimeout(() => this._release(), wait);
		}

		_dropHeld() { clearTimeout(this._holdTimer); this._held = ""; }

		_release() {
			const raw = this._held;
			this._held = "";
			if (!raw || this._muted) return;
			const { text, addressed } = addressedText(raw);
			if (!normalise(text)) return; // "computer" alone, or noise
			this.opts.onUtterance(text, { addressed });
		}

		// _startLevel opens a second mic stream for the meter. Without it
		// (refused, no AudioContext) the voice works the same, unmetered.
		_startLevel() {
			const md = typeof navigator !== "undefined" && navigator.mediaDevices;
			const AC = typeof window !== "undefined" && (window.AudioContext || window.webkitAudioContext);
			if (!md || !md.getUserMedia || !AC) return;
			const gen = this._gen;
			md.getUserMedia({ audio: true }).then((stream) => {
				if (gen !== this._gen || !this._running) {
					stream.getTracks().forEach((t) => t.stop());
					return;
				}
				const ctx = new AC();
				// A context made outside a click may start suspended.
				if (ctx.state === "suspended" && ctx.resume) ctx.resume().catch(() => {});
				const analyser = ctx.createAnalyser();
				analyser.fftSize = 1024;
				ctx.createMediaStreamSource(stream).connect(analyser);
				const a = { stream, ctx, analyser, buf: new Float32Array(analyser.fftSize), env: 0, timer: 0 };
				// setInterval, not requestAnimationFrame: the meter is
				// cheap and rAF stops in a background tab, which would
				// leave the envelope stuck where it was.
				a.timer = setInterval(() => this._tick(a), 1000 / LEVEL_HZ);
				this._audio = a;
			}).catch(() => { /* no meter; listening carries on */ });
		}

		_tick(a) {
			let target = 0;
			if (!this._muted) {
				a.analyser.getFloatTimeDomainData(a.buf);
				target = levelOf(a.buf);
			}
			a.env = envelope(a.env, target, 1000 / LEVEL_HZ);
			this.opts.onLevel(a.env);
		}

		_stopLevel() {
			const a = this._audio;
			this._audio = null;
			if (!a) return;
			clearInterval(a.timer);
			a.stream.getTracks().forEach((t) => t.stop());
			a.ctx.close().catch(() => {});
			this.opts.onLevel(0);
		}
	}

	// levelOf turns a frame of samples into 0..1: RMS in decibels,
	// placed between a quiet room and loud speech, since speech sits low
	// on a linear scale and would barely move the meter.
	function levelOf(buf) {
		let sum = 0;
		for (let i = 0; i < buf.length; i++) sum += buf[i] * buf[i];
		const rms = Math.sqrt(sum / (buf.length || 1));
		if (rms <= 0) return 0;
		const db = 20 * Math.log10(rms);
		return Math.min(1, Math.max(0, (db - FLOOR_DB) / (CEIL_DB - FLOOR_DB)));
	}

	// envelope moves the shown level toward the measured one, quickly up
	// and slowly down (one-pole, time constants ATTACK_MS and RELEASE_MS).
	function envelope(prev, target, dtMs) {
		const tau = target > prev ? ATTACK_MS : RELEASE_MS;
		return prev + (target - prev) * (1 - Math.exp(-dtMs / tau));
	}

	TwBridgeVoice.phrases = {
		STOP, ENGAGE, COMMANDS, FILLER, normalise, isStopPhrase, isEngagePhrase,
		voiceCommand, addressedText, levelOf, envelope,
	};
	window.TwBridgeVoice = TwBridgeVoice;
})();
