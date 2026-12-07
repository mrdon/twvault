// The Play page: an 80x25 xterm.js screen wired to the game over a
// WebSocket. Binary frames carry raw bytes both ways (the game's CP437/ANSI
// output, the caller's keys); the one text frame from the page, "hangup",
// asks the server to drop carrier, "assist:" frames carry the built-in
// helper's views and the player's choices (assist.js; a view's port is
// drawn by portpanel.js), the server's
// "screen:pc" says the
// screen is a helper PC's, as UTF-8, and its "turns:N" gives the player's
// turns left. The server closes the socket when the game has
// ended, with the words to show in the close reason. A separate file, not
// inline, so the CSP can forbid inline script.
(function () {
	"use strict";

	const root = document.getElementById("play");
	if (!root) return; // a "can't play" message instead of the terminal

	const $ = (id) => document.getElementById(id);
	const els = { term: $("term"), status: $("play-status"), turns: $("play-turns"), hangup: $("play-hangup"),
		end: $("play-end"), endMsg: $("play-end-msg"),
		area: $("play-area"), helperBar: $("helper-bar"), helperPicks: $("helper-picks"),
		helperLayout: $("helper-layout"), helperSkin: $("helper-skin"), helperSkinLabel: $("helper-skin-label"),
		port: $("port-panel") };

	// Close codes the server uses for "you can't play now"; the terminal
	// is hidden for these since nothing was ever on it.
	const REFUSED_MIN = 4000;
	const BUSY = 4001;

	const vga = {
		black: "#000000", red: "#aa0000", green: "#00aa00", yellow: "#aa5500",
		blue: "#0000aa", magenta: "#aa00aa", cyan: "#00aaaa", white: "#aaaaaa",
		brightBlack: "#555555", brightRed: "#ff5555", brightGreen: "#55ff55", brightYellow: "#ffff55",
		brightBlue: "#5555ff", brightMagenta: "#ff55ff", brightCyan: "#55ffff", brightWhite: "#ffffff",
		background: "#000000", foreground: "#aaaaaa", cursor: "#aaaaaa", cursorAccent: "#000000",
		selectionBackground: "#00aaaa80",
	};

	let term, sock, online = false, hangingUp = false;
	let helper = null; // the built-in helper's front end (assist.js), once the server runs one
	let portPanel = null; // the port panel (portpanel.js), drawn from the helper's views
	const filter = new window.DosFilter();
	let pcScreen = null; // a TextDecoder once the server says it's a helper PC's screen

	function setStatus(text) { els.status.textContent = text; }

	// finish shows how the call ended, with the server's words when it
	// gave any.
	function finish(code, reason) {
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
		els.end.hidden = false;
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
		if (helper && helper.key(data)) return;
		const bytes = [];
		for (const ch of data) {
			const c = ch.codePointAt(0);
			if (c < 0x80) bytes.push(c);
		}
		if (bytes.length) sock.send(new Uint8Array(bytes));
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

	function connect() {
		const scheme = location.protocol === "https:" ? "wss:" : "ws:";
		sock = new WebSocket(scheme + "//" + location.host + root.dataset.ws);
		sock.binaryType = "arraybuffer";
		setStatus("Dialing…");
		sock.addEventListener("open", () => {
			online = true;
			els.hangup.disabled = false;
			setStatus("Connected");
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
				// The game's daily turns left, as the game last showed them.
				if (e.data.startsWith("turns:")) {
					const n = Number(e.data.slice(6));
					els.turns.textContent = n === 1 ? "1 turn left" : n.toLocaleString() + " turns left";
					els.turns.hidden = false;
				}
				return;
			}
			const bytes = new Uint8Array(e.data);
			term.write(pcScreen ? pcScreen.decode(bytes, { stream: true }) : filter.write(bytes));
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
			scrollback: 0, drawBoldTextInBrightColors: true, customGlyphs: true,
		});
		// The canvas renderer, loaded before open so xterm.js never builds
		// its DOM renderer: that one injects <style> elements and style
		// attributes, which the CSP (rightly) blocks.
		term.loadAddon(new window.CanvasAddon.CanvasAddon());
		term.open(els.term);
		term.onData(sendKeys);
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
		fit();
		addEventListener("resize", fit);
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
