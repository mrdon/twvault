// The Play page: an 80x25 xterm.js screen wired to the game over a
// WebSocket. Binary frames carry raw bytes both ways (the game's CP437/ANSI
// output, the caller's keys); the one text frame from the page, "hangup",
// asks the server to drop carrier, "assist:" frames carry the built-in
// helper's views and the player's choices (assist.js; a view's port is
// drawn by portpanel.js), the server's
// "screen:pc" says the
// screen is a helper PC's, as UTF-8, and its "turns:N" gives the player's
// turns left. The server closes the socket when the game has
// ended, with the words to show in the close reason; a server restart
// closes it with 4013 (the call is kept), and the page calls back by
// itself, keeping the screen, for the new server to repaint. A separate file, not
// inline, so the CSP can forbid inline script.
(function () {
	"use strict";

	const root = document.getElementById("play");
	if (!root) return; // a "can't play" message instead of the terminal

	const $ = (id) => document.getElementById(id);
	const els = { term: $("term"), status: $("play-status"), turns: $("play-turns"), hangup: $("play-hangup"),
		end: $("play-end"), endMsg: $("play-end-msg"), endLog: $("play-end-log"), again: $("play-again"),
		area: $("play-area"), helperBar: $("helper-bar"), helperPicks: $("helper-picks"),
		helperLayout: $("helper-layout"), helperSkin: $("helper-skin"), helperSkinLabel: $("helper-skin-label"),
		port: $("port-panel"), feedback: $("feedback"), termFont: $("term-font") };

	// Close codes the server uses for "you can't play now"; the terminal
	// is hidden for these since nothing was ever on it.
	const REFUSED_MIN = 4000;
	const BUSY = 4001;
	// The server is restarting (a deploy) and kept the call: the page
	// calls back by itself, and the next server carries on where the
	// game was, repainting the screen. Until it answers (the old server
	// may still be parking the call, or already gone), these closes are
	// retried, for up to RECONNECT_FOR.
	const RESUME = 4013;
	const RETRY = new Set([BUSY, 4011, RESUME, 1001, 1006, 1011, 1012, 1013]);
	const RECONNECT_FOR = 90000;
	let reconnectUntil = 0, retries = 0;

	const vga = window.TwChunks.vga; // chunkplay.js

	let term, sock, online = false, hangingUp = false;
	let helper = null; // the built-in helper's front end (assist.js), once the server runs one
	let portPanel = null; // the port panel (portpanel.js), drawn from the helper's views
	let feedback = null; // the feedback box (feedback.js), for a local tester
	const filter = new window.DosFilter();
	let pcScreen = null; // a TextDecoder once the server says it's a helper PC's screen

	function setStatus(text) { els.status.textContent = text; }

	// finish shows how the call ended, with the server's words when it
	// gave any.
	function finish(code, reason) {
		if (code === RESUME && !reconnectUntil) reconnectUntil = Date.now() + RECONNECT_FOR;
		if (reconnectUntil && RETRY.has(code) && !hangingUp) {
			if (Date.now() < reconnectUntil) {
				reconnect(reason);
				return;
			}
			reason = "The server took too long to come back. Call again in a minute.";
		}
		reconnectUntil = 0;
		// Someone else is on: the page itself says who, and offers an email.
		if (code === BUSY) {
			online = false; // no "leave the call?" prompt: there is none
			location.replace(location.pathname + "?busy=1");
			return;
		}
		online = false;
		els.hangup.disabled = true;
		if (helper) helper.offline(); // nothing it offers can run now
		let msg = reason;
		if (!msg) msg = hangingUp ? "Hung up." : "Connection lost. Call again in a minute.";
		if (code >= REFUSED_MIN) root.hidden = true;
		else term.write("\x1b[0m\r\n\x1b[90mNO CARRIER\x1b[0m");
		setStatus(code >= REFUSED_MIN ? "" : "Offline");
		els.endMsg.textContent = msg;
		// Over the play area, not under it: a layout that fills the
		// window (hud) would leave it below the fold, and a reason such
		// as "You opened this game in another window." (4012) must be
		// seen. Only a restart's call reconnects by itself (RESUME).
		els.area.before(els.end);
		els.end.hidden = false;
		els.end.scrollIntoView({ block: "nearest" });
		if (code < REFUSED_MIN) watchCallEnd();
	}

	// watchCallEnd shows the work after the call (saving, the rivals'
	// moves) as the game page's job log does, polling its JSON until it
	// ends. Calling again meanwhile would find the game busy, so that
	// button waits for it.
	function watchCallEnd() {
		const url = els.endLog.getAttribute("data-job");
		let seen = false;
		const poll = () => {
			fetch(url, { credentials: "same-origin", cache: "no-store" }).then((r) => (r.ok ? r.json() : null)).then((j) => {
				// Only this call's: running, or just ended (a call with no
				// rivals is done in a moment).
				const ours = j && j.kind === "call" && (j.state === "running" || j.age < 60);
				if (!ours) {
					if (seen) els.again.hidden = false;
					setStatus("Offline");
					return;
				}
				seen = true;
				window.drawJobLog(els.endLog, j.lines);
				els.endLog.hidden = false;
				els.again.hidden = j.state === "running";
				// The call is over but not done with until it's saved.
				setStatus(j.state === "running" ? "Saving…" : "Offline");
				if (j.state === "running") setTimeout(poll, 1000);
				// The call decided the game: its ending, in this terminal.
				else if (j.ending && window.TwPlayEnding) window.TwPlayEnding({ term, url: j.ending, root, end: els.end, setStatus, refit: fit });
			}, () => setTimeout(poll, 5000));
		};
		poll();
	}

	// reconnect calls back after a restart, keeping what the terminal
	// shows: the server repaints it once the call is picked up.
	function reconnect(reason) {
		online = false;
		els.hangup.disabled = true;
		setStatus("Reconnecting…");
		els.endMsg.textContent = reason && retries === 0 ? reason : "Reconnecting…";
		els.area.before(els.end);
		els.end.hidden = false;
		const delay = Math.min(5000, 1000 * ++retries);
		setTimeout(connect, delay);
	}

	function hangUp() {
		if (!online || hangingUp) return;
		hangingUp = true;
		els.hangup.disabled = true;
		setStatus("Hanging up…");
		sock.send("hangup");
	}

	// What xterm.js sends is what an ANSI terminal sent a BBS: ESC [ A for
	// the arrows, CR for Enter, DEL for Backspace. Characters outside ASCII
	// have no CP437 meaning to a door, so they are dropped.
	function sendKeys(data) {
		if (!online || hangingUp) return;
		// A key for the game (or the helper) means the player is back at
		// the prompt: xterm.js scrolls down for its own keys, this covers
		// the input method's.
		term.scrollToBottom();
		if (helper && helper.key(data)) return;
		const bytes = [];
		for (const ch of data) {
			const c = ch.codePointAt(0);
			if (c < 0x80) bytes.push(c);
		}
		if (bytes.length) sock.send(new Uint8Array(bytes));
	}

	// screenLines is the bottom n non-blank lines of what the game shows,
	// as text, for a layout that answers the game's prompts (Bridge).
	function screenLines(n) {
		const buf = term.buffer.active, out = [];
		for (let y = buf.baseY + term.rows - 1; y >= buf.baseY && out.length < n; y--) {
			const line = buf.getLine(y);
			const text = line ? line.translateToString(true) : "";
			if (text.trim() || out.length) out.unshift(text);
		}
		while (out.length && !out[0].trim()) out.shift();
		return out;
	}

	// fit sizes the terminal: its font and, in a fill layout, its rows.
	//
	// By default it picks the largest font, in steps of half the VGA
	// font's native 16px so its pixels stay crisp, that fits the page's
	// width, at the classic 80x25.
	//
	// A helper layout can ask for more (assist-hud.css), on the play area:
	//   --term-fill: 1      the area takes the rest of the window's height
	//                       (--area-h) and the terminal the largest
	//                       whole-pixel font that fits both its column's
	//                       width and that height, less --term-reserve
	//                       (room kept under it, as for a report).
	//   --term-fill: width  the largest whole-pixel font that fits the
	//                       width, within the window's height (folded).
	//   --term-rows         in a fill: 25 (the default), "auto" (the font
	//                       the width allows, then as many rows as the
	//                       height holds) or a number (that many rows,
	//                       the font as the height allows, but not under
	//                       --term-min-font, default 14px: fewer rows then).
	// The terminal is where the time is spent, so there size beats
	// crispness. More rows only show more of what scrolled: 1.03d writes
	// lines and clears the screen (ESC[2J) before its few positioned
	// screens, so nothing it draws is anchored to row 25.
	//
	// A cell is a whole number of pixels, so 80 columns fill the width to
	// within 79px at best; the rows take up the height.
	//
	// The room is the box's less its frame (chromeY, roomWidth), measured
	// each time, since a skin's frame differs: assist.js refits after a
	// skin change.
	//
	// A cell's width is not quite in proportion to the font size (it is
	// rounded to whole pixels), so a fill is checked once drawn and shrunk
	// until the terminal is inside its room.
	const ROWS = 25, MAX_ROWS = 60;
	const clampN = (v, lo, hi) => Math.max(lo, Math.min(hi, v));

	function setRows(n) {
		if (window.TwPlayEnding && window.TwPlayEnding.on) n = ROWS; // an ending is drawn for 80x25
		if (term.rows !== n) term.resize(term.cols, n);
	}

	// The player may fix the terminal's text size instead (Settings in
	// the HUD's menu, Text in the page's bar): that many CSS pixels, so
	// the browser's zoom (Ctrl +/-) scales it as it does other text. Kept
	// in this browser only: the right size depends on its screen. Bigger
	// than the room scrolls (.crt.fixedfont).
	const FONT_KEY = "twmp.termFont";
	const FONT_SIZES = [12, 14, 16, 18, 20, 22, 24, 28, 32];

	function fixedFont() {
		let n = 0;
		try { n = parseInt(localStorage.getItem(FONT_KEY), 10); } catch { /* private mode */ }
		return FONT_SIZES.includes(n) ? n : 0;
	}

	// setFixedFont sets the size, 0 for auto (fit the room).
	function setFixedFont(n) {
		try {
			if (FONT_SIZES.includes(n)) localStorage.setItem(FONT_KEY, String(n));
			else localStorage.removeItem(FONT_KEY);
		} catch { /* private mode: this page only */ }
		if (els.termFont) els.termFont.value = String(fixedFont());
		if (term) fit();
	}
	window.TwTermFont = { sizes: FONT_SIZES, get: fixedFont, set: setFixedFont };

	function fontPicker() {
		const sel = els.termFont;
		if (!sel) return;
		for (const n of [0, ...FONT_SIZES]) {
			const o = document.createElement("option");
			o.value = String(n);
			o.textContent = n ? n + "px" : "Auto";
			sel.append(o);
		}
		sel.value = String(fixedFont());
		sel.addEventListener("change", () => { setFixedFont(parseInt(sel.value, 10)); sel.blur(); term.focus(); });
	}

	function fit() {
		const screen = els.term.querySelector(".xterm-screen");
		const cellW = screen.offsetWidth / term.cols / term.options.fontSize;
		const cellH = screen.offsetHeight / term.rows / term.options.fontSize;
		if (!cellW || !cellH) return;
		const room = fillRoom();
		const fixed = fixedFont();
		root.classList.toggle("fixedfont", fixed > 0);
		if (fixed) {
			// The rows a fill asks for "auto" still follow the height.
			setRows(room && room.rows === "auto" ? clampN(Math.floor(room.h / (fixed * cellH)), ROWS, MAX_ROWS) : ROWS);
			if (fixed !== term.options.fontSize) term.options.fontSize = fixed;
			return;
		}
		let size;
		if (room) {
			const byWidth = room.w / term.cols / cellW;
			const fontFor = (rows) => Math.min(byWidth, room.h / rows / cellH);
			let rows = ROWS;
			if (room.rows === "auto") {
				rows = clampN(Math.floor(room.h / (Math.floor(byWidth) * cellH)), ROWS, MAX_ROWS);
			} else if (room.rows > ROWS) {
				rows = room.rows;
				if (fontFor(rows) < room.minFont) rows = clampN(Math.floor(room.h / (room.minFont * cellH)), ROWS, room.rows);
			}
			setRows(rows);
			// One over the estimate, then shrink until it fits: the cell
			// ratio measured at this size can be a step off at the next,
			// and fitting only downwards would then keep a font a step
			// smaller than the room allows.
			size = clampN(Math.floor(fontFor(rows)) + 1, 8, 40);
		} else {
			setRows(ROWS);
			// A cell is 9/16 of the VGA font's size, rounded down: wider
			// at 24px (13px) than at 16px (8px) in proportion, so the
			// ratio measured at one size can promise a step that won't
			// fit. Never count on less than 9/16.
			size = clampN(Math.floor(roomWidth() / term.cols / Math.max(cellW, 9 / 16) / 8) * 8, 8, 24);
		}
		if (size !== term.options.fontSize) term.options.fontSize = size;
		if (room) requestAnimationFrame(shrinkToFit);
	}

	// sum adds up a computed style's lengths.
	function sum(cs, ...props) {
		return props.reduce((n, p) => n + (parseFloat(cs[p]) || 0), 0);
	}
	const PAD_X = ["paddingLeft", "paddingRight"], PAD_Y = ["paddingTop", "paddingBottom"];
	const EDGE_X = [...PAD_X, "borderLeftWidth", "borderRightWidth"];
	const EDGE_Y = [...PAD_Y, "borderTopWidth", "borderBottomWidth"];

	// roomWidth is the width the terminal's screen may take: the box's
	// inside, less the terminal element's own padding and border (a
	// skin's sunken edge around the screen). A box that hugs the screen
	// (a skin's window narrower than its column: justify-self other than
	// stretch) may grow to its grid column's width.
	function roomWidth() {
		const rs = getComputedStyle(root);
		let w = root.clientWidth;
		if (rs.justifySelf !== "stretch" && rs.justifySelf !== "normal" && getComputedStyle(els.area).display === "grid") {
			w = gridColumnWidth(rs) - sum(rs, "borderLeftWidth", "borderRightWidth");
		}
		return w - sum(rs, ...PAD_X) - sum(getComputedStyle(els.term), ...EDGE_X);
	}

	// gridColumnWidth is the width of the play area's grid track(s) the
	// terminal's box sits in.
	function gridColumnWidth(rs) {
		const as = getComputedStyle(els.area);
		const tracks = as.gridTemplateColumns.split(" ").map(parseFloat);
		const gap = parseFloat(as.columnGap) || 0;
		const start = (parseInt(rs.gridColumnStart, 10) || 1) - 1;
		let end = parseInt(rs.gridColumnEnd, 10);
		end = end < 0 ? tracks.length + 1 + end : (end || start + 2) - 1;
		const span = tracks.slice(start, end);
		return span.reduce((a, b) => a + b, 0) + gap * (span.length - 1);
	}

	// chromeY is the height the terminal's box takes beyond the screen:
	// its padding and border, the terminal element's, and whatever frame
	// a layout's skin put in the box with it (a title bar over it, a
	// status line under it), which changes with the skin. Absolutely
	// placed children (the command layout's menu) float over the screen
	// and take none.
	function chromeY() {
		let y = sum(getComputedStyle(root), ...EDGE_Y) + sum(getComputedStyle(els.term), ...EDGE_Y);
		for (const c of root.children) {
			if (c === els.term) continue;
			const cs = getComputedStyle(c);
			if (cs.display === "none" || cs.position === "absolute" || cs.position === "fixed") continue;
			y += c.offsetHeight + sum(cs, "marginTop", "marginBottom");
		}
		return y;
	}

	// fillRoom is the terminal's room in a --term-fill layout, or null,
	// with the rows asked for. In a full fill it also sets the area's
	// height, from where it starts to the window's foot.
	function fillRoom() {
		const as = getComputedStyle(els.area);
		const mode = as.getPropertyValue("--term-fill").trim();
		const rowsVar = as.getPropertyValue("--term-rows").trim();
		const rows = rowsVar === "auto" ? "auto" : (parseInt(rowsVar, 10) || ROWS);
		const minFont = parseFloat(as.getPropertyValue("--term-min-font")) || 14;
		if (mode === "width") {
			els.area.style.removeProperty("--area-h");
			return { w: roomWidth(), h: Math.max(200, innerHeight - 20 - chromeY()), rows: ROWS, minFont };
		}
		if (mode !== "1") {
			els.area.style.removeProperty("--area-h");
			return null;
		}
		const top = els.area.getBoundingClientRect().top + scrollY;
		// What is under it stays in view: in the hud layout the page's
		// bar. A dialog (feedback) is over the page, not under it.
		let below = 0;
		for (let n = els.area.nextElementSibling; n; n = n.nextElementSibling) {
			if (n.hidden || n.offsetHeight === 0 || n.tagName === "DIALOG") continue;
			below += n.offsetHeight + sum(getComputedStyle(n), "marginTop", "marginBottom");
		}
		// The page's own foot padding (a layout's, see assist-hud.css).
		const pad = parseFloat(getComputedStyle(els.area.parentElement).paddingBottom) || 0;
		const areaH = Math.max(420, Math.floor(innerHeight - top - pad - below));
		els.area.style.setProperty("--area-h", areaH + "px");
		const reserve = parseFloat(as.getPropertyValue("--term-reserve")) || 0;
		return { w: roomWidth(), h: areaH - reserve - chromeY(), rows, minFont };
	}

	// shrinkToFit steps the font down until the screen is inside its
	// room; with more rows than 25 asked for, it drops rows instead once
	// the font would go under --term-min-font.
	function shrinkToFit() {
		const room = fillRoom();
		if (!room || fixedFont()) return;
		const screen = els.term.querySelector(".xterm-screen");
		const size = term.options.fontSize;
		const over = screen.offsetHeight - room.h;
		if (screen.offsetWidth <= room.w && over <= 0) return;
		if (screen.offsetWidth <= room.w && term.rows > ROWS && size - 1 < room.minFont) {
			setRows(Math.max(ROWS, term.rows - Math.ceil(over / (screen.offsetHeight / term.rows))));
		} else if (size > 8) {
			term.options.fontSize = size - 1;
		} else {
			return;
		}
		requestAnimationFrame(shrinkToFit);
	}

	function connect() {
		const scheme = location.protocol === "https:" ? "wss:" : "ws:";
		sock = new WebSocket(scheme + "//" + location.host + root.dataset.ws);
		sock.binaryType = "arraybuffer";
		setStatus("Dialing…");
		sock.addEventListener("open", () => {
			online = true;
			els.hangup.disabled = false;
			setStatus("Connected");
			if (reconnectUntil) {
				// Back: the restart notice goes once the game answers.
				els.end.hidden = true;
				pcScreen = null;
			}
			term.focus();
		});
		sock.addEventListener("message", (e) => {
			if (typeof e.data === "string") {
				// Playing through a helper: the screen is its PC's, already
				// rendered as UTF-8 text, not the door's CP437 bytes.
				if (e.data === "screen:pc") pcScreen = new TextDecoder();
				// The built-in helper's view (assist.js draws it).
				if (e.data.startsWith("assist:")) {
					if (!helper) helper = startHelper();
					const v = JSON.parse(e.data.slice(7));
					helper.setView(v);
					if (!portPanel) portPanel = new window.TwPortPanel(els.port, els.area);
					portPanel.show(v.port);
				}
				// A game event for the hud's log (assist-hud-events.js).
				if (e.data.startsWith("event:")) window.TwEventText.keep(e.data.slice(6));
				// The game's daily turns left, as the game last showed them.
				if (e.data.startsWith("turns:")) {
					const n = Number(e.data.slice(6));
					els.turns.textContent = n === 1 ? "1 turn left" : n.toLocaleString() + " turns left";
					els.turns.hidden = false;
				}
				return;
			}
			reconnectUntil = 0;
			retries = 0;
			const bytes = new Uint8Array(e.data);
			const text = pcScreen ? pcScreen.decode(bytes, { stream: true }) : filter.write(bytes);
			term.write(text);
			if (feedback) feedback.wrote(text);
		});
		sock.addEventListener("close", (e) => finish(e.code, e.reason));
	}

	function startHelper() {
		els.helperBar.hidden = false;
		els.helperPicks.hidden = false;
		return new window.TwHelper({
			send: (input) => { if (online) sock.send("assist:" + JSON.stringify(input)); },
			area: els.area, crt: root, bar: els.helperBar,
			layoutPicker: els.helperLayout, skinPicker: els.helperSkin, skinLabel: els.helperSkinLabel,
			focusTerm: () => term.focus(),
			prefsBox: els.helperPicks,
			typeKeys: (keys) => sendKeys(keys),
			screen: (n) => screenLines(n),
			// Bridge's spoken "feedback: ...": the Feedback box's send,
			// with the page's state, as if typed there.
			sendFeedback: (body) => {
				if (!feedback) return false;
				feedback.text.value = body;
				feedback.send();
				return true;
			},
		});
	}

	async function main() {
		try { await document.fonts.load('16px "IBM VGA"'); } catch { /* fall back */ }
		// customGlyphs: xterm draws box-drawing, block and shade characters
		// itself, filling each cell exactly. The VGA font's own glyphs leave
		// seams between cells when scaled by 1.5 (24px cells are 13.5px wide).
		term = new window.Terminal({
			cols: 80, rows: 25,
			fontFamily: '"IBM VGA", monospace', fontSize: 16, lineHeight: 1, letterSpacing: 0,
			theme: vga, cursorBlink: true, cursorStyle: "underline",
			scrollback: 2000, drawBoldTextInBrightColors: true, customGlyphs: true,
		});
		// The canvas renderer, loaded before open so xterm.js never builds
		// its DOM renderer: that one injects <style> elements and style
		// attributes, which the CSP (rightly) blocks.
		term.loadAddon(new window.CanvasAddon.CanvasAddon());
		term.open(els.term);
		term.onData(sendKeys);
		// 2,000 lines to read back (termscroll.js); typing goes back down.
		window.TwTermScroll(term, els.term, "More below: click, or type to carry on");
		// An input method (ibus, fcitx) claims every key: keydown says only
		// "Process", and xterm.js then guesses the text from its textarea
		// on a timer, losing one of two keys typed close together. Keep
		// xterm.js out of those keys and take what was typed from the
		// textarea's input events, which can arrive after the next keydown.
		// Only while the input method has the keys: keys xterm.js takes
		// in keypress (capitals, space) can still raise an input event,
		// which xterm.js knows to skip and this listener would send twice.
		term.attachCustomKeyEventHandler((e) => !(e.type === "keydown" && e.key === "Process"));
		let viaIME = false;
		els.term.addEventListener("keydown", (e) => { viaIME = e.key === "Process"; }, true);
		const typed = { insertText: null, insertLineBreak: "\r", deleteContentBackward: "\x7f" };
		els.term.addEventListener("input", (e) => {
			if (!viaIME || !(e.inputType in typed)) return;
			e.stopPropagation(); // capture phase: xterm.js's own listener never sees it
			e.target.value = "";
			const keys = typed[e.inputType] ?? e.data;
			if (keys) sendKeys(keys);
		}, true);
		window.twTerm = term; // for debugging and tests
		if (els.feedback && window.TwFeedback) {
			feedback = new window.TwFeedback({ box: els.feedback, term, screen: els.term, helper: () => helper,
				connected: () => online });
		}
		fontPicker();
		fit();
		addEventListener("resize", fit);
		// A skin's own font (win95's) can arrive after the first fit and
		// change its frame's height.
		document.fonts.addEventListener("loadingdone", fit);
		root.addEventListener("click", () => term.focus());
		// Hanging up drops carrier mid-game: ask first, since quitting the
		// game (Q) is the usual way out.
		els.hangup.addEventListener("click", () => {
			if (window.confirm("Hang up? The game saves where you are, as if your modem dropped carrier.")) hangUp();
			else term.focus();
		});
		// Leaving mid-call drops carrier (the server hangs up for you), but
		// a stray Ctrl+W shouldn't end a turn unasked.
		addEventListener("beforeunload", (e) => { if (online && !hangingUp) e.preventDefault(); });
		connect();
	}

	main();
})();
