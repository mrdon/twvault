// The Bridge orders at the game's own prompt (mode "prompt": the helper
// isn't ready, the game itself asks something): getting past it.
// Methods of TwBridgeOrders (assist-bridge-orders.js), loaded after it.
//
//   advance  "skip to the game": Enter at each pause until the game
//            asks something real or the helper is ready
//   backout  an order heard at a prompt: type the classifier's keys
//            that back out of it, wait for the helper to be ready
//            (Enter at pauses on the way), then run the order as a plan
(function () {
	"use strict";

	const dbg = (kind, data) => { if (window.TwBridgeDebug) window.TwBridgeDebug.log(kind, data); };
	// PAUSED is a last screen line that waits only for a key to go on.
	const PAUSED = /\[Pause\]|press (?:space|enter|any key|return)|<more>|\[more\]/i;
	const ADVANCE_MS = 900;
	const ADVANCE_MAX = 25;
	const BACKOUT_MS = 6000; // how long backing out may take
	const POLL_MS = 150;

	const P = window.TwBridgeOrders.prototype;

	// advance presses Enter at each pause until the game asks
	// something real (it says what) or the helper is ready.
	P.advance = function (text) {
		dbg("advance", { text });
		const epoch = this.epoch;
		let n = 0, before = "";
		const step = () => {
			if (epoch !== this.epoch) { // stopped, or new words
				if (this.last && /Skipping/.test(this.last.note)) this.last = null;
				return;
			}
			const v = this.h.view;
			if (this.mode(v) !== "prompt") {
				this.last = { note: "In the game.", kind: "done" };
				this.redraw();
				return;
			}
			const lines = this.h.screen(3), tail = lines[lines.length - 1] || "", now = lines.join("\n");
			if (!PAUSED.test(tail) || n >= ADVANCE_MAX || (n > 0 && now === before)) {
				this.last = { note: "The game asks: " + tail.trim(), kind: "" };
				dbg("advance stopped", { presses: n, tail });
				this.redraw();
				return;
			}
			before = now;
			n++;
			this.h.typeKeys("\r");
			setTimeout(step, ADVANCE_MS);
		};
		this.last = { note: "Skipping ahead\u2026", kind: "" };
		this.redraw();
		step();
	};

	// backout types a.keys to leave the game's prompt, then, once the
	// helper is ready, runs the order as a plan. Pauses on the way get
	// Enter; if the helper isn't ready in BACKOUT_MS it says why.
	P.backout = function (text, a) {
		const epoch = this.epoch, until = Date.now() + BACKOUT_MS;
		const ready = () => { const v = this.h.view; return !!(v && v.ready && !v.running && !v.offline); };
		dbg("backout", { text, keys: a.keys });
		if (!ready()) this.h.typeKeys(a.keys);
		this.last = { note: "Leaving the game's prompt for \u201C" + text + "\u201D\u2026", kind: "" };
		this.redraw();
		let pressed = 0;
		const wait = () => {
			if (epoch !== this.epoch) return; // stopped, or new words
			if (ready()) {
				dbg("backout done", { text, presses: pressed });
				this.last = null;
				this.plan(text, "ask", a);
				this.redraw();
				return;
			}
			const lines = this.h.screen(3), tail = (lines[lines.length - 1] || "").trim();
			if (Date.now() >= until) {
				dbg("backout failed", { text, tail });
				this.last = { note: "Couldn't get back to the Command prompt for \u201C" + text + "\u201D" +
					(tail ? "; the game asks: " + tail : ""), kind: "failed" };
				this.redraw();
				return;
			}
			if (PAUSED.test(tail) && Date.now() - (this.pressedAt || 0) >= ADVANCE_MS) {
				this.pressedAt = Date.now();
				pressed++;
				this.h.typeKeys("\r");
			}
			setTimeout(wait, POLL_MS);
		};
		setTimeout(wait, POLL_MS);
	};
})();
