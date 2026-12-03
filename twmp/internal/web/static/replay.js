// The replay viewer: plays a recorded turn's screen output in the same
// 80x25 terminal as the Play page. The server sends the output once, as
// chunks with their times on the game's clock ({t: ms, d: base64}); this
// writes them out at that pace, cutting long pauses short. Back rewinds
// by redrawing from the start up to the earlier time: the output is all
// there is, so it is the only way to get the screen as it was.
(function () {
	"use strict";

	const root = document.getElementById("replay");
	if (!root) return;

	const $ = (id) => document.getElementById(id);
	const els = { term: $("term"), play: $("replay-play"), back: $("replay-back"), time: $("replay-time") };

	const BACK_MS = 10000; // how far Back goes
	const MAX_GAP = 1500; // a longer pause (the player thinking) plays as this long
	const TICK = 40;

	const vga = {
		black: "#000000", red: "#aa0000", green: "#00aa00", yellow: "#aa5500",
		blue: "#0000aa", magenta: "#aa00aa", cyan: "#00aaaa", white: "#aaaaaa",
		brightBlack: "#555555", brightRed: "#ff5555", brightGreen: "#55ff55", brightYellow: "#ffff55",
		brightBlue: "#5555ff", brightMagenta: "#ff55ff", brightCyan: "#55ffff", brightWhite: "#ffffff",
		background: "#000000", foreground: "#aaaaaa", cursor: "#aaaaaa", cursorAccent: "#000000",
		selectionBackground: "#00aaaa80",
	};

	let term, filter, chunks = [], duration = 0;
	let pos = 0, next = 0, timer = null;

	const clock = (ms) => {
		const s = Math.floor(ms / 1000);
		return Math.floor(s / 60) + ":" + String(s % 60).padStart(2, "0");
	};

	function show() {
		els.time.textContent = clock(pos) + " / " + clock(duration);
		els.play.textContent = timer ? "Pause" : (next >= chunks.length ? "Play again" : "Play");
	}

	function decode(b64) {
		const s = atob(b64);
		const b = new Uint8Array(s.length);
		for (let i = 0; i < s.length; i++) b[i] = s.charCodeAt(i);
		return b;
	}

	// writeTo writes every chunk up to time t.
	function writeTo(t) {
		while (next < chunks.length && chunks[next].t <= t) {
			term.write(filter.write(chunks[next].bytes));
			next++;
		}
	}

	// seek redraws the screen as it was at time t.
	function seek(t) {
		term.reset();
		filter = new window.DosFilter();
		next = 0;
		pos = Math.max(0, Math.min(t, duration));
		writeTo(pos);
		show();
	}

	function tick() {
		if (next < chunks.length && chunks[next].t - pos > MAX_GAP) pos = chunks[next].t - MAX_GAP;
		pos = Math.min(pos + TICK, duration);
		writeTo(pos);
		if (next >= chunks.length) pause();
		show();
	}

	function play() {
		if (timer) return;
		if (next >= chunks.length) seek(Number(root.dataset.from) || 0);
		timer = setInterval(tick, TICK);
		show();
	}

	function pause() {
		clearInterval(timer);
		timer = null;
		show();
	}

	// fit picks the largest font, in steps of half the VGA font's native
	// 16px so its pixels stay crisp, that fits the page's width.
	function fit() {
		const cell = els.term.querySelector(".xterm-screen").offsetWidth / term.cols / term.options.fontSize;
		if (!cell) return;
		const box = root.clientWidth - 2 * parseFloat(getComputedStyle(root).paddingLeft);
		const size = Math.max(8, Math.min(24, Math.floor(box / term.cols / cell / 8) * 8));
		if (size !== term.options.fontSize) term.options.fontSize = size;
	}

	async function main() {
		try { await document.fonts.load('16px "IBM VGA"'); } catch { /* fall back */ }
		term = new window.Terminal({
			cols: 80, rows: 25,
			fontFamily: '"IBM VGA", monospace', fontSize: 16, lineHeight: 1, letterSpacing: 0,
			theme: vga, cursorBlink: false, cursorStyle: "underline", disableStdin: true,
			scrollback: 0, drawBoldTextInBrightColors: true, customGlyphs: true,
		});
		// The canvas renderer: the DOM one injects styles the CSP blocks.
		term.loadAddon(new window.CanvasAddon.CanvasAddon());
		term.open(els.term);
		window.twTerm = term; // for debugging and tests
		fit();
		addEventListener("resize", fit);

		const resp = await fetch(root.dataset.src, { credentials: "same-origin" });
		if (!resp.ok) {
			els.time.textContent = await resp.text();
			return;
		}
		const data = await resp.json();
		chunks = (data.chunks || []).map((c) => ({ t: c.t, bytes: decode(c.d) }));
		duration = Math.max(data.duration || 0, chunks.length ? chunks[chunks.length - 1].t : 0);
		els.play.addEventListener("click", () => (timer ? pause() : play()));
		els.back.addEventListener("click", () => seek(pos - BACK_MS));
		els.play.disabled = els.back.disabled = false;
		seek(Number(root.dataset.from) || 0);
		play();
	}

	main();
})();
