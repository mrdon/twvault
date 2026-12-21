// Bridge's tones (docs/bridge.md, Talking back): a few short sounds so the
// player knows the computer heard, is working, has a plan, is under way,
// stopped, or wants attention, without looking away from the terminal.
// Made here with Web Audio, our own: no sound files, nothing borrowed from
// the show.
(function () {
	"use strict";

	// Each tone is a few notes: [frequency Hz, start s, length s].
	const TONES = {
		heard: [[1320, 0, 0.06]],
		working: [[880, 0, 0.05], [990, 0.07, 0.05]],
		ready: [[880, 0, 0.07], [1175, 0.08, 0.07], [1480, 0.16, 0.1]],
		engaged: [[660, 0, 0.08], [990, 0.09, 0.14]],
		stopped: [[990, 0, 0.08], [660, 0.09, 0.14]],
		alert: [[1400, 0, 0.12], [1050, 0.16, 0.12], [1400, 0.32, 0.12]],
	};
	const VOLUME = 0.08;

	let ctx = null;
	// context: browsers keep audio suspended until the page has been used,
	// so a tone before that is silently skipped rather than queued.
	function context() {
		const AC = window.AudioContext || window.webkitAudioContext;
		if (!AC) return null;
		if (!ctx) ctx = new AC();
		if (ctx.state === "suspended") ctx.resume().catch(() => {});
		return ctx;
	}

	function play(name) {
		const notes = TONES[name];
		const ac = notes && context();
		if (!ac || ac.state !== "running") return;
		const t0 = ac.currentTime + 0.01;
		for (const [f, at, len] of notes) {
			const osc = ac.createOscillator();
			const gain = ac.createGain();
			osc.type = "sine";
			osc.frequency.value = f;
			// A quick rise and fall, so notes chirp instead of clicking.
			gain.gain.setValueAtTime(0, t0 + at);
			gain.gain.linearRampToValueAtTime(VOLUME, t0 + at + 0.008);
			gain.gain.exponentialRampToValueAtTime(0.0001, t0 + at + len);
			osc.connect(gain).connect(ac.destination);
			osc.start(t0 + at);
			osc.stop(t0 + at + len + 0.02);
		}
	}

	window.TwBridgeTones = { play, names: Object.keys(TONES) };
})();
