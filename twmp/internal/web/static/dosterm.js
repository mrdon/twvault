// dosterm turns a DOS ANSI-BBS byte stream (what a door wrote to the
// modem) into text xterm.js renders the way ANSI.SYS did. It is a port of
// twvault's internal/term.Filter, which does this job for twvault's own
// browser build; keep the two in step.
//   - CP437 bytes -> Unicode (box drawing, blocks, etc.)
//   - colours -> explicit 24-bit VGA palette, bold -> bright (no bold font)
//   - ESC[2J also homes the cursor, like ANSI.SYS
//   - DOS-style immediate wrap at column 80
(function () {
	"use strict";

	const COLS = 80;
	// CP437 0x80-0xFF. Below 0x80 a byte stream is ASCII; control codes
	// are handled, not drawn.
	const HIGH = "ÇüéâäàåçêëèïîìÄÅÉæÆôöòûùÿÖÜ¢£¥₧ƒáíóúñÑªº¿⌐¬½¼¡«»" +
		"░▒▓│┤╡╢╖╕╣║╗╝╜╛┐└┴┬├─┼╞╟╚╔╩╦╠═╬╧╨╤╥╙╘╒╓╫╪┘┌█▄▌▐▀" +
		"αßΓπΣσµτΦΘΩδ∞φε∩≡±≥≤⌠⌡÷≈°∙·√ⁿ²■ ";
	const decode = [];
	for (let i = 0; i < 256; i++) decode.push(i < 0x80 ? String.fromCharCode(i) : HIGH[i - 0x80]);

	// The standard VGA text-mode palette, by VGA colour number.
	const VGA = [
		[0x00, 0x00, 0x00], [0x00, 0x00, 0xAA], [0x00, 0xAA, 0x00], [0x00, 0xAA, 0xAA],
		[0xAA, 0x00, 0x00], [0xAA, 0x00, 0xAA], [0xAA, 0x55, 0x00], [0xAA, 0xAA, 0xAA],
		[0x55, 0x55, 0x55], [0x55, 0x55, 0xFF], [0x55, 0xFF, 0x55], [0x55, 0xFF, 0xFF],
		[0xFF, 0x55, 0x55], [0xFF, 0x55, 0xFF], [0xFF, 0xFF, 0x55], [0xFF, 0xFF, 0xFF],
	];
	// ANSI colour index (30-37 order) -> VGA colour number.
	const ANSI_TO_VGA = [0, 4, 2, 6, 1, 5, 3, 7];
	const defaults = () => ({ fg: 7, bg: 0, bold: false, blink: false, rev: false, conceal: false });

	const TEXT = 0, ESC = 1, ESC_SKIP = 2, CSI = 3;

	function DosFilter() {
		this.state = TEXT;
		this.csi = "";
		this.col = 0;
		this.saved = 0;
		this.cur = defaults();
	}

	// write takes a Uint8Array and returns the text to give xterm.js.
	DosFilter.prototype.write = function (bytes) {
		const out = [];
		for (let i = 0; i < bytes.length; i++) {
			const b = bytes[i];
			switch (this.state) {
			case TEXT:
				this.text(out, b);
				break;
			case ESC:
				this.state = TEXT;
				if (b === 0x5b) { // [
					this.state = CSI;
					this.csi = "";
				} else if (b === 0x1b) {
					this.state = ESC;
				} else if (b === 0x37) { // 7: save cursor
					this.saved = this.col;
					out.push("\x1b7" + this.sgrString());
				} else if (b === 0x38) { // 8: restore cursor
					this.col = this.saved;
					out.push("\x1b8" + this.sgrString());
				} else if (b >= 0x20 && b <= 0x2f) {
					this.state = ESC_SKIP;
				}
				break;
			case ESC_SKIP:
				this.state = TEXT;
				break;
			case CSI:
				if (b >= 0x40 && b <= 0x7e) {
					this.state = TEXT;
					this.handleCSI(out, String.fromCharCode(b), this.csi);
				} else if (b === 0x1b) { // a new escape interrupts this one
					this.state = ESC;
				} else if (b === 0x18 || b === 0x1a) { // CAN/SUB abort it
					this.state = TEXT;
				} else if (b < 0x20) { // other controls act mid-sequence
					this.text(out, b);
				} else if (this.csi.length < 64) {
					this.csi += String.fromCharCode(b);
				}
				break;
			}
		}
		return out.join("");
	};

	// text handles a byte outside any escape sequence.
	DosFilter.prototype.text = function (out, b) {
		if (b === 0x1b) {
			this.state = ESC;
		} else if (b === 0x0d) {
			this.col = 0;
			out.push("\r");
		} else if (b === 0x0a || b === 0x07) {
			out.push(String.fromCharCode(b));
		} else if (b === 0x08) {
			if (this.col > 0) {
				this.col--;
				out.push("\b");
			}
		} else if (b === 0x09) {
			// An explicit move: a real tab could pass column 80.
			this.moveCol(out, Math.min((Math.floor(this.col / 8) + 1) * 8, COLS - 1));
		} else if (b === 0x0c) {
			this.col = 0;
			out.push("\x1b[2J\x1b[H");
		} else if (b < 0x20 || b === 0x7f) {
			// other control codes aren't printed
		} else {
			out.push(decode[b]);
			if (++this.col >= COLS) { // ANSI.SYS wraps immediately
				this.col = 0;
				out.push("\r\n");
			}
		}
	};

	DosFilter.prototype.moveCol = function (out, to) {
		const d = to - this.col;
		if (d > 0) out.push("\x1b[" + d + "C");
		else if (d < 0) out.push("\x1b[" + (-d) + "D");
		this.col = to;
	};

	const clamp = (v, lo, hi) => Math.max(lo, Math.min(v, hi));
	const arg = (ps, i, def) => (i < ps.length && ps[i] > 0 ? ps[i] : def);

	DosFilter.prototype.handleCSI = function (out, cmd, raw) {
		if (/[?=<>]/.test(raw)) return; // private modes mean nothing to ANSI.SYS
		const ps = raw === "" ? [] : raw.split(";").map((v) => parseInt(v, 10) || 0);
		switch (cmd) {
		case "m":
			this.sgr(ps);
			out.push(this.sgrString());
			break;
		// Moves are re-emitted clamped: BBS output often says ESC[255C for
		// "right edge".
		case "H": case "f":
			this.col = clamp(arg(ps, 1, 1) - 1, 0, COLS - 1);
			out.push("\x1b[" + arg(ps, 0, 1) + ";" + (this.col + 1) + "H");
			break;
		case "C":
			this.moveCol(out, clamp(this.col + arg(ps, 0, 1), 0, COLS - 1));
			break;
		case "D":
			this.moveCol(out, clamp(this.col - arg(ps, 0, 1), 0, COLS - 1));
			break;
		case "J":
			if (arg(ps, 0, 0) === 2) { // ANSI.SYS also homes the cursor
				this.col = 0;
				out.push("\x1b[2J\x1b[H");
			} else {
				out.push("\x1b[" + raw + "J");
			}
			break;
		// ANSI.SYS saves only the position; xterm also restores colours,
		// so reassert the current ones.
		case "s":
			this.saved = this.col;
			out.push("\x1b[s");
			break;
		case "u":
			this.col = this.saved;
			out.push("\x1b[u" + this.sgrString());
			break;
		case "A": case "B": case "K": case "n": case "r":
			out.push("\x1b[" + raw + cmd);
			break;
		}
	};

	DosFilter.prototype.sgr = function (ps) {
		if (ps.length === 0) ps = [0];
		const c = this.cur;
		for (let i = 0; i < ps.length; i++) {
			const p = ps[i];
			if (p === 0) Object.assign(c, defaults());
			else if (p === 1) c.bold = true;
			else if (p === 22) c.bold = false;
			else if (p === 5 || p === 6) c.blink = true;
			else if (p === 25) c.blink = false;
			else if (p === 7) c.rev = true;
			else if (p === 27) c.rev = false;
			else if (p === 8) c.conceal = true;
			else if (p === 28) c.conceal = false;
			else if (p >= 30 && p <= 37) c.fg = p - 30;
			else if (p === 39) c.fg = 7;
			else if (p >= 40 && p <= 47) c.bg = p - 40;
			else if (p === 49) c.bg = 0;
			else if (p >= 90 && p <= 97) { c.fg = p - 90; c.bold = true; }
			else if (p === 38 || p === 48) { // extended colour: skip its arguments
				if (ps[i + 1] === 5) i += 2;
				else if (ps[i + 1] === 2) i += 4;
			}
		}
	};

	DosFilter.prototype.sgrString = function () {
		const c = this.cur;
		let fg = ANSI_TO_VGA[c.fg] + (c.bold ? 8 : 0);
		let bg = ANSI_TO_VGA[c.bg];
		if (c.rev) [fg, bg] = [bg, fg];
		if (c.conceal) fg = bg;
		const f = VGA[fg], k = VGA[bg];
		return "\x1b[0" + (c.blink ? ";5" : "") + ";38;2;" + f.join(";") + ";48;2;" + k.join(";") + "m";
	};

	window.DosFilter = DosFilter;
})();
