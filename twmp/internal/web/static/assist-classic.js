// The "classic" layout for the built-in helper (assist.js is the
// controller): the terminal at its normal size, unframed, as a BBS
// caller had it, with two things of the helper's:
//
//   the bar   a thin strip under the terminal, in the layout's skin
//             (bbs or win95): the "here" items as buttons (Trade at this
//             port, Auto-haggle, Again, a pair's trade, Explore), each
//             with its key; how the last errand ended (the Note, a
//             failure lit); while an errand runs its label, progress, a
//             bar and Stop (Esc).
//   the menu  "$" at the command prompt opens a box over the terminal,
//             TWX Proxy's way, in the game's own font and colours (no
//             skin: it is always ANSI): every section, report and
//             setting, picked by the same keys. Questions are put in it
//             one at a time, as the game puts its own, whichever way the
//             item was picked (a bar button or a key), and a report is
//             shown in it until a key.
//
// Future: slash-commands typed at the game's prompt in the TWHELP
// dialect ("/trade", "/haggle best") would be read in key() below,
// before keys go to the game (docs/helper.md). Not yet: "/" is the
// game's.
(function () {
	"use strict";
	const { el, sectionsOf, section, items, usable, anyUsable, reportCells, reportLinks, statusText } = window.TwHelperKit;
	const ESC = "\x1b";
	const SEGMENTS = 12; // blocks in the bar's progress meter
	// What xterm.js sends for the keys that scroll the menu or a report.
	const SCROLL = { "\x1b[A": -1, "\x1b[B": 1, "\x1b[5~": -10, "\x1b[6~": 10, "\x1bOA": -1, "\x1bOB": 1 };

	function hereItems(v) {
		const s = section(v, "here");
		return s && Array.isArray(s.items) ? s.items : [];
	}

	// progressOf reads "3 of 10" out of an errand's progress, or null.
	function progressOf(text) {
		const m = /(\d[\d,]*)\s+of\s+(\d[\d,]*)/.exec(text || "");
		if (!m) return null;
		const done = Number(m[1].replace(/,/g, "")), all = Number(m[2].replace(/,/g, ""));
		return all > 0 ? Math.min(1, done / all) : null;
	}

	class ClassicLayout {
		// bbs first: the default, as minimal's was.
		static skins = ["bbs", "win95"];
		// The bar says what the status line did.
		static statusLine = false;

		constructor(h, { crt }) {
			this.h = h;
			this.crt = crt;
			this.open = false; // the menu is up
			this.box = el("div", "cl-menu");
			this.box.hidden = true;
			this.box.setAttribute("role", "dialog");
			this.box.setAttribute("aria-label", "Helper menu");
			crt.append(this.box);
			this.bar = el("div", "cl-bar");
			this.bar.setAttribute("role", "toolbar");
			this.bar.setAttribute("aria-label", "Helper");
			this.bar.hidden = true;
			crt.after(this.bar);
		}
		mount() { this.bar.hidden = false; }
		unmount() { this.open = false; this.box.hidden = true; this.bar.hidden = true; this.kept = null; }
		roots() { return [this.bar]; }

		key(data) {
			const h = this.h, v = h.view;
			if (h.reportOpen && v && v.report) {
				if (data in SCROLL) this.scroll(data);
				else {
					// "$" goes straight to the menu: the next keys are
					// surely meant for the helper, not the game.
					this.open = data === "$" && anyUsable(v);
					h.closeReport();
				}
				return true;
			}
			if (h.asking) return h.askKey(data);
			if (this.open) {
				if (data === ESC || data === "$") { this.open = false; h.render(); return true; }
				if (data in SCROLL) { this.scroll(data); return true; }
				const k = data.toLowerCase();
				const it = items(v).find((i) => i.key && i.key.toLowerCase() === k && usable(v, i));
				if (it) this.choose(it);
				return true;
			}
			if (data === "$" && anyUsable(v)) {
				this.toggleMenu(true);
				return true;
			}
			// (TWHELP slash-commands would be read here.)
			return false;
		}

		toggleMenu(open) {
			this.open = open && anyUsable(this.h.view);
			this.h.render();
			this.h.focusTerm();
		}

		// choose picks an item from the menu or the bar: its questions go
		// in the box, typed at the terminal, either way.
		choose(it) {
			this.open = false; // run() is done with the menu; asking keeps the box
			this.h.choose(it);
			this.h.focusTerm();
		}

		render() {
			this.renderBar();
			this.renderBox();
		}

		// ---- the bar ----

		// renderBar keeps the buttons that stay (the same item, or Stop)
		// and only updates them: views arrive several times a second
		// during an errand, and a button replaced between press and
		// release never gets its click.
		renderBar() {
			const h = this.h, v = h.view;
			const old = this.kept || new Map();
			const kept = new Map();
			const take = (key, make) => {
				const e = old.get(key) || make();
				kept.set(key, e);
				return e;
			};
			const out = [];
			if (v && v.running) {
				out.push(this.running(v.running, take));
			} else if (h.busy()) {
				out.push(el("span", "cb-msg", "Helper: starting…"));
			} else if (v && v.ready) {
				for (const it of hereItems(v)) {
					const b = take("item:" + it.id, () => this.button(() => this.choose(b.item)));
					b.item = it;
					b.replaceChildren(...(it.key ? [el("span", "cb-key", it.key)] : []), document.createTextNode(it.label));
					b.title = it.detail || "";
					window.TwTip.attach(b, it.more);
					b.disabled = !!h.asking;
					out.push(b);
				}
				const menu = take("menu", () => {
					const m = this.button(() => this.toggleMenu(!this.open));
					m.classList.add("cb-menu");
					m.append(el("span", "cb-key", "$"), document.createTextNode("Menu"));
					m.title = "All of the helper: reports, settings, every item ($ at the prompt)";
					return m;
				});
				out.push(menu);
				if (v.note) {
					const n = el("span", "cb-note" + (v.note_kind === "failed" ? " failed" : ""), v.note);
					n.setAttribute("role", v.note_kind === "failed" ? "alert" : "status");
					out.push(n);
				}
			} else {
				out.push(el("span", "cb-msg", statusText(v, "")));
			}
			this.kept = kept;
			this.bar.replaceChildren(...out);
		}

		// running is the errand's part of the bar: what, how far, a meter
		// and Stop. Esc stops too (assist.js).
		running(r, take) {
			const g = el("span", "cb-running");
			g.append(el("span", "cb-rlabel", r.label + (r.progress ? ": " + r.progress : "")));
			const meter = el("span", "cb-meter");
			const p = progressOf(r.progress);
			if (p === null) meter.classList.add("busy");
			const on = p === null ? 0 : Math.round(p * SEGMENTS);
			for (let i = 0; i < SEGMENTS; i++) meter.append(el("span", i < on ? "on" : ""));
			const stop = take("stop", () => {
				const b = this.button(() => this.h.stop());
				b.classList.add("cb-stop");
				return b;
			});
			stop.textContent = r.stopping ? "Stopping…" : "Stop (Esc)";
			stop.disabled = !!r.stopping;
			g.append(meter, stop);
			return g;
		}

		button(onClick) {
			const b = el("button", "cb-btn");
			b.type = "button";
			b.addEventListener("click", onClick);
			return b;
		}

		// ---- the $ menu ----

		renderBox() {
			const h = this.h, v = h.view;
			const ready = anyUsable(v);
			if (!ready) this.open = false;
			const report = h.reportOpen && v && v.report;
			const show = !!report || (ready && (this.open || !!h.asking));
			this.box.hidden = !show;
			if (!show) { this.size = 0; return; }
			this.box.replaceChildren();
			this.box.append(el("div", "cm-title", "Kelvin Helper" + (v.sector ? "  ·  Sector " + v.sector : "")));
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
		// The size is kept while the box stays open, so the menu and the
		// questions after it read in one size.
		fit() {
			const set = (n) => { for (const k of [8, 16, 24]) this.box.classList.toggle("cm-s" + k, k === n); };
			if (this.size) { set(this.size); return; }
			const scr = this.crt.querySelector(".xterm-screen");
			const cell = scr ? scr.offsetWidth / 80 : 9; // the VGA font is 9 by 16
			this.size = Math.max(8, Math.min(24, Math.round(cell * 16 / 9 / 8) * 8));
			set(this.size);
			if (this.size > 16 && this.box.scrollHeight > this.box.clientHeight) set(this.size = 16);
		}

		drawMenu(v) {
			const foot = el("div", "cm-foot", "Main> pick a key, Esc to close");
			for (const s of sectionsOf(v)) {
				// Not Ready: only what sends the game nothing.
				const its = (s.items || []).filter((it) => usable(v, it));
				if (!its.length) continue;
				this.box.append(el("div", "cm-head", s.title));
				for (const it of its) {
					const row = el("div", "cm-item");
					// A keyless item is picked by click; no "<>" for it.
					row.append(el("span", "cm-key", it.key ? "<" + it.key + ">" : ""), el("span", "cm-label", " " + it.label));
					if (it.detail) row.append(el("span", "cm-detail", "  " + it.detail));
					row.addEventListener("click", (e) => { e.stopPropagation(); this.choose(it); });
					// The highlighted entry's longer explanation goes in
					// the foot line while the pointer is on it.
					if (it.more) {
						row.classList.add("has-more");
						row.addEventListener("pointerenter", () => {
							if (!foot.classList.contains("cm-more")) foot.dataset.was = foot.textContent;
							foot.textContent = it.more;
							foot.classList.add("cm-more");
						});
						row.addEventListener("pointerleave", () => { foot.textContent = foot.dataset.was || ""; foot.classList.remove("cm-more"); });
					}
					this.box.append(row);
				}
			}
			this.box.append(foot);
		}

		// drawAsk puts the questions as the game does: those answered
		// above, the current one with its default in brackets and a
		// cursor; choices are numbered, and a click picks one too.
		drawAsk(a) {
			const h = this.h;
			this.box.append(el("div", "cm-head", a.item.label));
			a.asks.forEach((q, i) => {
				if (i > a.i) return;
				const line = el("div", "cm-ask");
				line.append(el("span", "cm-prompt", q.prompt));
				const choices = Array.isArray(q.choices) ? q.choices : [];
				choices.forEach((c, n) => {
					const pick = el("span", "cm-pick");
					pick.append(el("span", "cm-key", " (" + (n + 1) + ")"), el("span", "cm-choice", " " + c));
					if (i === a.i) pick.addEventListener("click", (e) => { e.stopPropagation(); h.askKey(String(n + 1)); h.focusTerm(); });
					line.append(pick);
				});
				if (q.default) line.append(el("span", "cm-def", " [" + q.default + "]"));
				line.append(el("span", "cm-prompt", "? "));
				if (i < a.i) {
					line.append(el("span", "cm-answer", a.answers[i] || q.default || ""));
				} else {
					line.append(el("span", "cm-answer", a.answer), el("span", "cm-cursor", "_"));
				}
				this.box.append(line);
			});
			if (a.item.note) this.box.append(el("div", "cm-note", a.item.note));
			const q = a.asks[a.i];
			const pick = Array.isArray(q.choices) && q.choices.length ? "a number to pick, " : "";
			this.box.append(el("div", "cm-foot", pick + "Enter for the default, Esc to go back"));
		}

		// drawReport lays a Report out in the box, its columns padded to
		// line up in the terminal's font.
		drawReport(r) {
			if (r.title) this.box.append(el("div", "cm-head", r.title));
			const cols = Array.isArray(r.columns) ? r.columns.map(String) : [];
			// The box is text in the terminal's font: a model's Markdown
			// loses its marks.
			const rows = r.markdown ? reportCells(r).map((c) => c.map(window.TwMarkdown.plain)) : reportCells(r);
			const table = cols.length > 1 || rows.some((c) => c.length > 1);
			const width = [];
			if (table) {
				for (const row of [cols, ...rows]) row.forEach((c, i) => { width[i] = Math.max(width[i] || 0, c.length); });
			}
			const line = (cells) => cells.map((c, i) => (i < cells.length - 1 ? c.padEnd(width[i]) : c)).join("  ");
			if (cols.length) this.box.append(el("div", "cm-cols", table ? line(cols) : cols.join("  ")));
			for (const row of rows) this.box.append(el("div", table ? "cm-row" : "cm-line", table ? line(row) : row.join("")));
			if (!rows.length) this.box.append(el("div", "cm-row", "Nothing to show."));
			const links = reportLinks(r, "cm-links");
			if (links) this.box.append(links);
			this.box.append(el("div", "cm-foot", "any key to close"));
		}
	}

	(window.TwHelperLayouts ||= {}).classic = ClassicLayout;
})();
