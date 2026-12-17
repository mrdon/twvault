// The product terminal's shared parts, and a player for timed screen
// output: the replay viewer's chunk format ({chunks: [{t: ms, d: base64,
// w: a pause prompt}], duration, marks}), as the server sends a recorded
// call (replays) or a game's ending (games_ending.go, package ending).
//
// TwChunks.Player plays a stream on an xterm.js terminal through the
// product's DosFilter, each chunk once its time has come. A chunk with
// w set is a door's "press any key" prompt: the player stops there
// until key() (any key, or a click), then carries straight on. skip()
// jumps to the "final" mark (the last screen, drawn whole) and waits at
// its prompt; from there, to the end. Endings use it with scrollback 0
// and the cursor hidden (written to xterm.js directly: DosFilter drops
// private modes such as ESC[?25l, as ANSI.SYS did).
(function () {
	"use strict";

	const vga = {
		black: "#000000", red: "#aa0000", green: "#00aa00", yellow: "#aa5500",
		blue: "#0000aa", magenta: "#aa00aa", cyan: "#00aaaa", white: "#aaaaaa",
		brightBlack: "#555555", brightRed: "#ff5555", brightGreen: "#55ff55", brightYellow: "#ffff55",
		brightBlue: "#5555ff", brightMagenta: "#ff55ff", brightCyan: "#55ffff", brightWhite: "#ffffff",
		background: "#000000", foreground: "#aaaaaa", cursor: "#aaaaaa", cursorAccent: "#000000",
		selectionBackground: "#00aaaa80",
	};

	function decode(b64) {
		const s = atob(b64 || "");
		const b = new Uint8Array(s.length);
		for (let i = 0; i < s.length; i++) b[i] = s.charCodeAt(i);
		return b;
	}

	// parse turns the server's JSON into chunks with their bytes.
	function parse(data) {
		const chunks = (data.chunks || []).map((c) => ({ t: c.t, bytes: decode(c.d), wait: !!c.w }));
		const duration = Math.max(data.duration || 0, chunks.length ? chunks[chunks.length - 1].t : 0);
		return { chunks, duration, marks: data.marks || {} };
	}

	async function fetchMovie(url) {
		const resp = await fetch(url, { credentials: "same-origin", cache: "no-store" });
		if (!resp.ok) throw new Error(await resp.text());
		return parse(await resp.json());
	}

	// Player plays a parsed stream on term. Callbacks: onWait(bool) as
	// a prompt is reached and answered, onEnd() at the end.
	function Player(term) {
		let chunks = [], duration = 0, marks = {}, next = 0, t0 = 0, raf = 0, filter = null, waiting = false;
		const self = { onWait: null, onEnd: null };

		function reset() {
			cancelAnimationFrame(raf);
			raf = 0;
			term.reset();
			term.write("\x1b[?25l");
			filter = new window.DosFilter();
			next = 0;
		}
		function writeTo(t, stopAtWait) {
			let out = "", hit = false;
			while (next < chunks.length && chunks[next].t <= t) {
				if (chunks[next].wait && stopAtWait) { hit = true; break; }
				out += filter.write(chunks[next++].bytes);
			}
			if (out) term.write(out);
			return hit;
		}
		function wait(on) {
			waiting = on;
			if (self.onWait) self.onWait(on);
		}
		function end() {
			raf = 0;
			if (self.onEnd) self.onEnd();
		}
		function frame(now) {
			if (writeTo(now - t0, true)) { raf = 0; wait(true); return; }
			if (next < chunks.length) raf = requestAnimationFrame(frame);
			else end();
		}
		self.load = (m) => { chunks = m.chunks; duration = m.duration; marks = m.marks || {}; reset(); };
		self.play = () => { reset(); waiting = false; t0 = performance.now(); raf = requestAnimationFrame(frame); };
		// key answers a pause prompt; false when none is waiting.
		self.key = () => {
			if (!waiting) return false;
			wait(false);
			next++;
			if (next >= chunks.length) { end(); return true; }
			t0 = performance.now() - chunks[next].t;
			raf = requestAnimationFrame(frame);
			return true;
		};
		self.skip = () => {
			cancelAnimationFrame(raf);
			raf = 0;
			if (waiting) wait(false);
			const f = marks.final;
			if (f !== undefined && next < f) { reset(); next = f; }
			else if (waiting) next++;
			let out = "";
			while (next < chunks.length && !chunks[next].wait) out += filter.write(chunks[next++].bytes);
			if (out) term.write(out);
			if (next < chunks.length) wait(true);
			else end();
		};
		self.stop = () => { cancelAnimationFrame(raf); raf = 0; waiting = false; };
		self.waiting = () => waiting;
		self.playing = () => raf !== 0 || waiting;
		Object.defineProperty(self, "duration", { get: () => duration });
		return self;
	}

	// keys wires the page's keys to a player while it plays: Esc skips
	// to the final screen, any other key (or a click on el) answers a
	// prompt. It returns a function that unwires them. A click on the
	// terminal focuses xterm.js's hidden textarea: keys typed there are
	// the player's, not a form's (the play page's terminal has it focused
	// all along).
	function keys(player, el) {
		const down = (e) => {
			if (!player.playing()) return;
			const field = e.target.closest && e.target.closest("input, textarea, select");
			if (field && !field.closest(".xterm")) return;
			if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); player.skip(); return; }
			if (["Shift", "Control", "Alt", "Meta"].includes(e.key)) return;
			e.stopPropagation(); // not to the finished call's terminal
			if (player.waiting()) { e.preventDefault(); player.key(); }
		};
		const click = () => player.key();
		addEventListener("keydown", down, true);
		el.addEventListener("click", click);
		return () => { removeEventListener("keydown", down, true); el.removeEventListener("click", click); };
	}

	window.TwChunks = { vga, decode, parse, fetchMovie, Player, keys };
})();
