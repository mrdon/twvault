// The "command" layout for the built-in helper (assist.js is the
// controller): TWX Proxy's way. Nothing on screen but the status line
// until "$" at the command prompt opens a boxed menu over the terminal,
// drawn in the game's font and colours. Keys pick items; questions are
// put inline one at a time, as the game puts its own; a report is shown
// in the box until a key. No skins: it is always ANSI.
(function () {
	"use strict";
	const { el, sectionsOf, items, reportCells } = window.TwHelperKit;
	const ESC = "\x1b";
	// What xterm.js sends for the keys that scroll a report.
	const SCROLL = { "\x1b[A": -1, "\x1b[B": 1, "\x1b[5~": -10, "\x1b[6~": 10, "\x1bOA": -1, "\x1bOB": 1 };

	class CommandLayout {
		constructor(h, { crt }) {
			this.h = h;
			this.crt = crt;
			this.open = false; // the menu is up
			this.box = el("div", "assist-cmd");
			this.box.hidden = true;
			this.box.setAttribute("role", "dialog");
			this.box.setAttribute("aria-label", "Helper menu");
			crt.append(this.box);
		}
		mount() { }
		unmount() { this.open = false; this.box.hidden = true; }

		key(data) {
			const h = this.h, v = h.view;
			if (h.reportOpen && v && v.report) {
				if (data in SCROLL) this.scroll(data);
				else {
					// "$" goes straight to the menu: the next keys are
					// surely meant for the helper, not the game.
					this.open = data === "$" && !!v.ready;
					h.closeReport();
				}
				return true;
			}
			if (h.asking) return h.askKey(data);
			if (this.open) {
				if (data === ESC || data === "$") { this.open = false; h.render(); return true; }
				if (data in SCROLL) { this.scroll(data); return true; }
				const k = data.toLowerCase();
				const it = items(v).find((i) => i.key && i.key.toLowerCase() === k);
				if (it) this.choose(it);
				return true;
			}
			if (data === "$" && v && v.ready) {
				this.open = true;
				h.render();
				return true;
			}
			return false;
		}

		choose(it) {
			this.open = false; // run() is done with the menu; asking keeps the box
			this.h.choose(it);
		}

		render() {
			const h = this.h, v = h.view;
			const ready = !!(v && v.ready);
			if (!ready) this.open = false;
			const report = h.reportOpen && v && v.report;
			const show = !!report || (ready && (this.open || !!h.asking));
			this.box.hidden = !show;
			if (!show) return;
			this.box.replaceChildren();
			this.box.append(el("div", "ac-title", "Kelvin Helper" + (v.sector ? "  ·  Sector " + v.sector : "")));
			if (report) this.drawReport(report);
			else if (h.asking) this.drawAsk(h.asking);
			else this.drawMenu(v);
			this.fit();
			// What still doesn't fit scrolls by keys, and the foot says so.
			const foot = this.box.lastElementChild;
			if (this.box.scrollHeight > this.box.clientHeight && !foot.textContent.startsWith("↑")) {
				foot.textContent = "↑ ↓ PgUp PgDn to scroll; " + foot.textContent;
			}
			this.box.scrollTop = 0;
		}

		scroll(data) {
			const line = parseFloat(getComputedStyle(this.box).lineHeight) || 20;
			this.box.scrollTop += SCROLL[data] * line;
		}

		// fit sizes the box's font to the terminal's (8, 16 or 24px, as
		// play.js fits it), by class: the CSP allows no inline style. A
		// long menu (8 pairs, planets) steps down a size to fit whole.
		fit() {
			const scr = this.crt.querySelector(".xterm-screen");
			const cell = scr ? scr.offsetWidth / 80 : 9; // the VGA font is 9 by 16
			let size = Math.max(8, Math.min(24, Math.round(cell * 16 / 9 / 8) * 8));
			const set = (n) => { for (const k of [8, 16, 24]) this.box.classList.toggle("ac-s" + k, k === n); };
			set(size);
			if (size > 16 && this.box.scrollHeight > this.box.clientHeight) set(16);
		}

		drawMenu(v) {
			for (const s of sectionsOf(v)) {
				if (!s.items || !s.items.length) continue;
				this.box.append(el("div", "ac-head", s.title));
				for (const it of s.items) {
					const row = el("div", "ac-item");
					row.append(el("span", "ac-key", "<" + it.key + ">"), el("span", "ac-label", " " + it.label));
					if (it.detail) row.append(el("span", "ac-detail", "  " + it.detail));
					row.addEventListener("click", (e) => { e.stopPropagation(); this.choose(it); });
					this.box.append(row);
				}
			}
			this.box.append(el("div", "ac-foot", "Main> pick a key, Esc to close"));
		}

		// drawAsk puts the questions as the game does: those answered
		// above, the current one with its default in brackets and a
		// cursor; choices are numbered.
		drawAsk(a) {
			this.box.append(el("div", "ac-head", a.item.label));
			a.asks.forEach((q, i) => {
				if (i > a.i) return;
				const line = el("div", "ac-ask");
				line.append(el("span", "ac-prompt", q.prompt));
				const choices = Array.isArray(q.choices) ? q.choices : [];
				choices.forEach((c, n) => line.append(el("span", "ac-key", " (" + (n + 1) + ")"), el("span", "ac-choice", " " + c)));
				if (q.default) line.append(el("span", "ac-def", " [" + q.default + "]"));
				line.append(el("span", "ac-prompt", "? "));
				if (i < a.i) {
					line.append(el("span", "ac-answer", a.answers[i] || q.default || ""));
				} else {
					line.append(el("span", "ac-answer", a.answer), el("span", "ac-cursor", "_"));
				}
				this.box.append(line);
			});
			const q = a.asks[a.i];
			const pick = Array.isArray(q.choices) && q.choices.length ? "a number to pick, " : "";
			this.box.append(el("div", "ac-foot", pick + "Enter for the default, Esc to go back"));
		}

		// drawReport lays a Report out in the box, its columns padded to
		// line up in the terminal's font.
		drawReport(r) {
			if (r.title) this.box.append(el("div", "ac-head", r.title));
			const cols = Array.isArray(r.columns) ? r.columns.map(String) : [];
			const rows = reportCells(r);
			const table = cols.length > 1 || rows.some((c) => c.length > 1);
			const width = [];
			if (table) {
				for (const row of [cols, ...rows]) row.forEach((c, i) => { width[i] = Math.max(width[i] || 0, c.length); });
			}
			const line = (cells) => cells.map((c, i) => (i < cells.length - 1 ? c.padEnd(width[i]) : c)).join("  ");
			if (cols.length) this.box.append(el("div", "ac-cols", table ? line(cols) : cols.join("  ")));
			for (const row of rows) this.box.append(el("div", table ? "ac-row" : "ac-line", table ? line(row) : row.join("")));
			if (!rows.length) this.box.append(el("div", "ac-row", "Nothing to show."));
			this.box.append(el("div", "ac-foot", "any key to close"));
		}
	}

	(window.TwHelperLayouts ||= {}).command = CommandLayout;
})();
