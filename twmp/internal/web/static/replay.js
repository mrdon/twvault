// The replay viewer: plays a recorded turn's screen output in the same
// 80x25 terminal as the Play page. The server sends the output once, as
// chunks with their times on the game's clock ({t: ms, d: base64}); this
// writes them out at that pace, cutting long pauses short. Going back
// redraws from the start up to the earlier time: the output is all there
// is, so it is the only way to get the screen as it was. It is a few KB a
// turn, so that is quick, and seeking never asks the server for anything.
//
// On a whole turn (watch.html) there is also a scrub bar, with ticks at
// the turn's highlights, and start and end markers that choose a clip;
// the Save clip form posts the range and the server checks it. Opened on
// a highlight or clip (data-stop), playing inside its range stops at its
// end, as the clip does; outside it, the turn plays on.
(function () {
	"use strict";

	const root = document.getElementById("replay");
	if (!root) return;

	const $ = (id) => document.getElementById(id);
	const els = {
		term: $("term"), play: $("replay-play"), back: $("replay-back"), time: $("replay-time"),
		scrub: $("scrub"), head: $("scrub-head"), range: $("scrub-range"), mIn: $("scrub-in"), mOut: $("scrub-out"),
		cin: $("clip-in"), cout: $("clip-out"), preview: $("clip-preview"), save: $("clip-save"),
		label: $("clip-range"), fStart: $("clip-start"), fEnd: $("clip-end"),
	};

	const BACK_MS = 10000; // how far Back goes
	const MAX_GAP = 1500; // a longer pause (the player thinking) plays as this long
	const TICK = 40;
	const MIN_CLIP = 1000; // as replays.MinClip
	const MAX_CLIP = Number(root.dataset.max) || 60000; // replays.MaxClip
	const DEF_CLIP = Number(root.dataset.default) || 15000; // replays.DefaultClip
	const bounded = !!root.dataset.stop;
	const S = window.TwScrub;

	const vga = {
		black: "#000000", red: "#aa0000", green: "#00aa00", yellow: "#aa5500",
		blue: "#0000aa", magenta: "#aa00aa", cyan: "#00aaaa", white: "#aaaaaa",
		brightBlack: "#555555", brightRed: "#ff5555", brightGreen: "#55ff55", brightYellow: "#ffff55",
		brightBlue: "#5555ff", brightMagenta: "#ff55ff", brightCyan: "#55ffff", brightWhite: "#ffffff",
		background: "#000000", foreground: "#aaaaaa", cursor: "#aaaaaa", cursorAccent: "#000000",
		selectionBackground: "#00aaaa80",
	};

	let term, scroller, filter, chunks = [], duration = 0;
	let pos = 0, next = 0, timer = null;
	// The clip: start and end (ms), limit the turn's length as the server
	// counts it (a clip must fit in it), stopAt where a preview stops.
	let start = Number(root.dataset.start) || 0, end = Number(root.dataset.end) || 0;
	let limit = 0, stopAt = -1;

	const clock = (ms) => {
		const s = Math.floor(ms / 1000);
		return Math.floor(s / 60) + ":" + String(s % 60).padStart(2, "0");
	};
	const clamp = S.clamp;
	const pct = (t) => (duration ? (100 * t) / duration : 0) + "%";

	function show() {
		els.time.textContent = clock(pos) + " / " + clock(duration);
		els.play.textContent = timer ? "Pause" : (next >= chunks.length || atClipEnd() ? "Play again" : "Play");
		if (!els.scrub) return;
		// Positions are set through the CSSOM, which the CSP allows.
		els.head.style.left = pct(pos);
		els.mIn.style.left = els.range.style.left = pct(start);
		els.mOut.style.left = pct(end);
		els.range.style.width = duration ? (100 * (end - start)) / duration + "%" : "0";
		els.scrub.setAttribute("aria-valuenow", Math.round(pos / 1000));
		els.label.textContent = clock(start) + " to " + clock(end) + " (" + ((end - start) / 1000).toFixed(1) + "s)";
		els.fStart.value = start;
		els.fEnd.value = end;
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

	// seek shows the screen as it was at time t: forward, by writing on;
	// back, by redrawing from the start.
	function seek(t) {
		t = clamp(t, 0, duration);
		if (!filter || t < pos) {
			term.reset();
			filter = new window.DosFilter();
			next = 0;
		}
		pos = t;
		writeTo(pos);
		show();
	}

	// seekSoon seeks at the next frame, so dragging redraws once a frame.
	let pending = null;
	function seekSoon(t) {
		if (pending === null) requestAnimationFrame(() => { seek(pending); pending = null; });
		pending = t;
	}

	function tick() {
		if (next < chunks.length && chunks[next].t - pos > MAX_GAP) pos = chunks[next].t - MAX_GAP;
		pos = Math.min(pos + TICK, duration);
		if (stopAt >= 0 && pos >= stopAt) {
			pos = stopAt;
			writeTo(pos);
			pause();
			return;
		}
		writeTo(pos);
		if (next >= chunks.length) pause();
		show();
	}

	// atClipEnd: a bounded replay stopped at its clip's end, where Play
	// plays the clip again.
	const atClipEnd = () => bounded && !timer && end > start && pos === end;

	function play() {
		if (timer) return;
		if (atClipEnd()) seek(start);
		else if (next >= chunks.length) seek(Number(root.dataset.from) || 0);
		if (bounded && pos >= start && pos < end) stopAt = end;
		timer = setInterval(tick, TICK);
		show();
	}

	function pause() {
		clearInterval(timer);
		timer = null;
		stopAt = -1;
		show();
	}

	// setStart and setEnd move one end of the clip (TwScrub.moveEdge);
	// snap is for I and O, which set it where the player is watching.
	function setEdge(edge, t, snap) {
		({ start, end } = S.moveEdge({ start, end }, edge, t,
			{ min: MIN_CLIP, max: MAX_CLIP, def: DEF_CLIP, limit, snap }));
		show();
	}
	const setStart = (t, snap) => setEdge("start", t, snap);
	const setEnd = (t, snap) => setEdge("end", t, snap);

	function preview() {
		pause();
		seek(start);
		stopAt = end;
		play();
	}

	// drag calls f with each pointer position over el while it is held.
	function drag(el, f) {
		el.addEventListener("pointerdown", (e) => {
			e.preventDefault();
			e.stopPropagation();
			el.setPointerCapture(e.pointerId);
			f(e);
			const move = (ev) => f(ev);
			el.addEventListener("pointermove", move);
			el.addEventListener("pointerup", () => el.removeEventListener("pointermove", move), { once: true });
		});
	}

	function timeAt(e) {
		const r = els.scrub.getBoundingClientRect();
		return clamp((e.clientX - r.left) / r.width, 0, 1) * duration;
	}

	function setupClip() {
		if (!els.scrub) return;
		drag(els.scrub, (e) => { stopAt = -1; seekSoon(timeAt(e)); });
		drag(els.mIn, (e) => { setStart(timeAt(e)); seekSoon(start); });
		drag(els.mOut, (e) => { setEnd(timeAt(e)); seekSoon(end); });
		// Ticks at the turn's highlights; clicking one chooses its moment.
		document.querySelectorAll("#moments li[data-tick]").forEach((li) => {
			const tk = document.createElement("div");
			tk.className = "scrub-tick";
			tk.title = li.dataset.text;
			tk.style.left = pct(Number(li.dataset.tick));
			els.scrub.appendChild(tk);
			drag(tk, () => {
				setStart(Number(li.dataset.start));
				setEnd(Number(li.dataset.end));
				seekSoon(start);
			});
		});
		els.cin.addEventListener("click", () => setStart(pos, true));
		els.cout.addEventListener("click", () => setEnd(pos, true));
		els.preview.addEventListener("click", preview);
		els.scrub.addEventListener("keydown", (e) => {
			const step = { ArrowLeft: -1000, ArrowRight: 1000, PageDown: -10000, PageUp: 10000 }[e.key];
			if (step) { e.preventDefault(); seek(pos + step); }
		});
		document.addEventListener("keydown", (e) => {
			// Shift+PageUp/PageDown read back from anywhere on the page;
			// the screen itself, focused, does that by itself.
			if (e.shiftKey && (e.key === "PageUp" || e.key === "PageDown") && !e.target.closest("#term")) {
				e.preventDefault();
				scroller.page(e.key === "PageUp" ? -1 : 1);
				return;
			}
			if (e.ctrlKey || e.metaKey || e.altKey || e.target.closest("input, textarea, select")) return;
			if (e.key === "i" || e.key === "I") setStart(pos, true);
			else if (e.key === "o" || e.key === "O") setEnd(pos, true);
		});
		if (limit >= MIN_CLIP) {
			// The page's range may come from a highlight longer than a clip may be.
			setStart(start);
			setEnd(Math.max(end, start + MIN_CLIP));
			els.cin.disabled = els.cout.disabled = els.preview.disabled = els.save.disabled = false;
		}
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
			scrollback: 2000, drawBoldTextInBrightColors: true, customGlyphs: true,
		});
		// The canvas renderer: the DOM one injects styles the CSP blocks.
		term.loadAddon(new window.CanvasAddon.CanvasAddon());
		term.open(els.term);
		// 2,000 lines to read back (termscroll.js). A seek back redraws
		// from the start after term.reset(), which empties the
		// scrollback too, so no line is ever there twice.
		scroller = window.TwTermScroll(term, els.term, "More below: click to return to the bottom");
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
		limit = data.duration || duration;
		els.play.addEventListener("click", () => (timer ? pause() : play()));
		els.back.addEventListener("click", () => seek(pos - BACK_MS));
		els.play.disabled = els.back.disabled = false;
		setupClip();
		seek(Number(root.dataset.from) || 0);
		play();
	}

	main();
})();
