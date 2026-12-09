// The "hud" layout for the built-in helper (assist.js is the
// controller), after the Windows-era helpers (docs/swath-reference.md):
// left the player's ship (view.ship); middle the game's terminal, as
// large as the column allows, the report under it; right the helper:
// title, running errand, the View's sections as button groups (pairs
// and planets as a list), the question form, a status bar of panes.
//
// One DOM for every skin: the skin is a class on each root (skin-*.css)
// and the --hs-* variables it sets. Keys stay the game's, except
// Alt+<key> (ESC then the key), which picks an item as a Windows
// menu's accelerator did.
(function () {
	"use strict";
	const { el, asksOf, sectionsOf, usable, reportCells, reportLinks, endsOn } = window.TwHelperKit;
	// isLong: an item asks for the player's own words (opens large).
	const isLong = (it) => asksOf(it).some((a) => a.long);
	const { ESC, SEGMENTS, sectionID, menuOf, num, SIDE, progressOf, message, settings, refit } = window.TwHud;

	class HudLayout {
		constructor(h, { area, crt }) {
			this.h = h;
			this.area = area;
			this.form = null; // the open question form, kept across renders
			this.stopBtn = null; // made on first use, kept across renders
			this.reporting = false; // the report pane is shown
			// Left of the terminal the ship, right the menu, under it the report.
			this.stats = el("aside", "assist-hud hud-stats");
			this.stats.setAttribute("aria-label", "Your ship");
			this.menu = el("aside", "assist-hud hud-menu");
			this.menu.setAttribute("aria-label", "Kelvin Helper");
			this.reportBox = el("section", "assist-hud hud-reportbox");
			this.reportBox.setAttribute("aria-label", "Report");
			// A long read (a script) or a long question (what Claude should
			// write) opens large, over the play area: too much for the
			// report strip or the side panel.
			this.veil = el("div", "hud-veil");
			this.big = el("div", "assist-hud hud-dialog hud-big");
			this.big.setAttribute("role", "dialog");
			this.big.setAttribute("aria-modal", "true");
			this.veil.hidden = this.big.hidden = true;
			this.bigSig = "";
			this.big.addEventListener("keydown", (e) => {
				if (e.key !== "Escape") return;
				e.preventDefault();
				if (this.h.asking) this.h.cancel(); else this.h.closeReport();
			});
			this.veil.addEventListener("click", () => { if (this.h.asking) this.h.cancel(); else this.h.closeReport(); });
			// Over the columns the menu bar (assist-hud-menu.js), with what
			// works anywhere: commands, reports, settings, help.
			this.menubar = new window.TwHudMenu(this);
			for (const r of this.panes()) r.hidden = true;
			this.frame(crt);
			crt.before(this.stats);
			crt.after(this.reportBox);
			area.append(this.menu);
		}

		// frame makes the terminal's window: a title bar over the screen
		// and a status line under it, put in the terminal's box (crt) on
		// mount so play.js counts them when it fits the font. Each skin
		// draws them its way (a Windows title bar, a door's bottom line,
		// a console's bands). The 98.css class names (title-bar, ...) are
		// for the win95 skin's vendored styles, the lcars-* ones for the
		// lcars skin's (vendor/lcars); each applies only in its skin.
		frame(crt) {
			this.crt = crt;
			this.term = crt.querySelector("#term");
			const game = crt.dataset.game || "";
			this.termBar = el("div", "hud-termbar title-bar lcars-bar horizontal");
			const ctl = el("span", "hud-termctl title-bar-controls");
			// Closing the game's window is hanging up (play.js asks first).
			// Minimize and Maximize are only the window's look.
			for (const name of ["minimize", "maximize", "close"]) {
				const b = el("button", "hud-tctl hud-t" + name);
				b.type = "button";
				b.tabIndex = -1;
				if (name !== "close") b.setAttribute("aria-hidden", "true");
				ctl.append(b);
			}
			const close = ctl.lastChild;
			close.classList.add("lcars-element", "button", "rounded");
			close.title = "Hang up";
			close.setAttribute("aria-label", "Hang up");
			close.addEventListener("click", (e) => {
				e.stopPropagation();
				const hangup = document.getElementById("play-hangup");
				if (hangup && !hangup.disabled) hangup.click();
			});
			this.termBar.append(el("span", "hud-termtitle title-bar-text lcars-title", "TradeWars 2002" + (game ? " \u2013 " + game : "")), ctl);
			this.termStatus = el("div", "hud-termstatus status-bar lcars-bar horizontal");
		}

		mount() {
			this.stats.hidden = false;
			this.menu.hidden = false;
			this.area.classList.add("withhud");
			this.menubar.mount(this.area);
			// The large dialog goes on the page (unmount takes it off).
			document.body.append(this.veil, this.big);
			// The page's bar (name, turns, Hang up) goes under the
			// terminal, a window's foot, and back over it on unmount.
			this.playbar = this.area.parentElement.querySelector(":scope > .playbar");
			// Last, after the feedback box too: a taskbar or a door's
			// bottom line sits at the screen's foot.
			const fb = document.getElementById("feedback");
			if (this.playbar) (fb && fb.parentElement === this.area.parentElement ? fb : this.area).after(this.playbar);
			this.term.before(this.termBar);
			this.term.after(this.termStatus);
			refit();
		}
		unmount() {
			for (const r of this.panes()) r.hidden = true;
			this.menubar.unmount();
			if (this.playbar) this.area.before(this.playbar);
			this.termBar.remove();
			this.termStatus.remove();
			// The skin went on the play area too (roots); not in others.
			for (const c of [...this.area.classList]) if (c.startsWith("skin-")) this.area.classList.remove(c);
			this.veil.remove();
			this.big.remove();
			this.big.replaceChildren();
			this.veil.hidden = this.big.hidden = true;
			this.bigSig = "";
			this.area.classList.remove("withhud", "hud-reporting");
			this.area.style.removeProperty("--term-reserve");
			this.reporting = false;
			this.form = null;
			refit();
		}
		panes() { return [this.stats, this.menu, this.reportBox]; }
		// The skin goes on the play area as well, so it can frame the
		// terminal, and on the page around it (assist-hud.css, :has).
		roots() { return [...this.panes(), this.area, this.menubar.node, this.menubar.dialog, this.big]; }
		focusAsk() {
			const f = this.form && this.form.node.querySelector("textarea, input, select");
			if (f) { f.focus(); if (f.select) f.select(); }
		}

		// key: Alt+<item key> picks the item; Esc closes an open question.
		// Everything else is the game's.
		key(data) {
			const h = this.h, v = h.view;
			if (h.asking && data === ESC) { h.cancel(); return true; }
			if (this.menubar.key(data)) return true;
			const m = /^\x1b([0-9A-Za-z])$/.exec(data);
			if (!m || !v) return false;
			const want = m[1].toUpperCase();
			for (const s of sectionsOf(v)) {
				for (const it of s.items || []) {
					if (String(it.key).toUpperCase() === want && usable(v, it)) { h.choose(it); return true; }
				}
			}
			return false;
		}

		render() {
			const h = this.h, v = h.view;
			const focused = this.form && this.form.node.contains(document.activeElement) ? document.activeElement : null;
			if (!h.asking) this.form = null;
			this.stats.replaceChildren(this.statsTitle(), this.side(v));
			this.menu.replaceChildren(this.title(v), this.main(v), this.status(v));
			this.menubar.render(v);
			this.termStatus.replaceChildren(...this.termPanes(v));
			const big = this.bigOf(v);
			this.renderBig(big, v);
			const report = !big && v && v.report && h.reportOpen ? v.report : null;
			if (report) this.reportBox.replaceChildren(this.report(report));
			this.reportBox.hidden = !report;
			// Opening or closing the report changes the terminal's room:
			// 220px (assist-hud.css) until it is drawn, then what it needs.
			if (!!report !== this.reporting) {
				this.reporting = !!report;
				this.area.classList.toggle("hud-reporting", this.reporting);
				this.area.style.removeProperty("--term-reserve");
				refit();
			}
			if (report) requestAnimationFrame(() => this.sizeReport());
			if (focused && this.form && this.form.node.contains(focused)) focused.focus();
		}

		// bigOf is what opens large: a question in the player's own words,
		// or a script's source.
		bigOf(v) {
			const h = this.h;
			if (h.asking) return isLong(h.asking.item) ? { ask: h.asking.item } : null;
			const r = v && v.report && h.reportOpen ? v.report : null;
			return r && r.code ? { report: r } : null;
		}

		// renderBig draws the large dialog when what it shows changes:
		// Views come several times a second, and the typing must stay.
		renderBig(big, v) {
			const acts = big && big.report ? this.reportItems(big.report, v) : [];
			const sig = !big ? "" : big.ask ? "ask:" + big.ask.id + "/" + big.ask.key :
				JSON.stringify(big.report) + acts.map((it) => it.id + usable(v, it)).join();
			if (sig === this.bigSig) return;
			const was = this.bigSig;
			this.bigSig = sig;
			this.veil.hidden = this.big.hidden = !big;
			if (!big) {
				this.big.replaceChildren();
				if (was && !this.h.asking) this.h.focusTerm();
				return;
			}
			const head = el("div", "hud-dtitle", big.ask ? big.ask.label : big.report.title || "Script");
			head.id = "hud-big-title";
			this.big.setAttribute("aria-labelledby", head.id);
			const body = el("div", "hud-dbody");
			if (big.ask) {
				if (big.ask.more) body.append(el("p", "hud-bigmore", big.ask.more));
				body.append(this.ask(big.ask));
				this.big.replaceChildren(head, body);
				this.focusAsk();
				return;
			}
			body.append(el("pre", "hud-code", reportCells(big.report).map((c) => c.join("  ")).join("\n")));
			const foot = el("div", "hud-dfoot");
			for (const it of acts) {
				const b = el("button", "hud-btn", it.label);
				b.type = "button";
				b.disabled = !usable(v, it);
				b.addEventListener("click", () => this.h.choose(it));
				foot.append(b);
			}
			const close = el("button", "hud-btn hud-default", "Close");
			close.type = "button";
			close.addEventListener("click", () => this.h.closeReport());
			foot.append(close);
			this.big.replaceChildren(head, body, foot);
			close.focus();
		}

		// reportItems are the View's items a report names (a draft's Run,
		// Save...), those the View still offers.
		reportItems(r, v) {
			const ids = Array.isArray(r.items) ? r.items : [];
			const all = sectionsOf(v).flatMap((s) => s.items || []);
			return ids.map((id) => all.find((it) => it.id === id)).filter(Boolean);
		}

		// sizeReport keeps the room under the terminal the report needs
		// whole (and the grid's gap), up to 220px; past that it scrolls.
		sizeReport() {
			const body = this.reportBox.querySelector(".hud-rbody");
			if (!body || this.reportBox.hidden) return;
			const need = this.reportBox.offsetHeight - body.clientHeight + body.scrollHeight + 8;
			const h = Math.min(220, Math.ceil(need)) + "px";
			if (this.area.style.getPropertyValue("--term-reserve") === h) return;
			this.area.style.setProperty("--term-reserve", h);
			refit();
		}

		statsTitle() {
			const t = el("div", "hud-title lcars-bar horizontal");
			t.append(el("span", "hud-title-text lcars-title", "Status"));
			return t;
		}

		title(v) {
			const t = el("div", "hud-title lcars-bar horizontal");
			t.append(el("span", "hud-title-text lcars-title", "Kelvin Helper"),
				el("span", "hud-title-sector", v && v.sector ? "Sector " + v.sector : ""));
			return t;
		}

		side(v) {
			const ship = v && v.ship;
			const side = el("div", "hud-side");
			for (const [name, rows] of SIDE) {
				const g = el("div", "hud-sgroup");
				g.append(el("div", "hud-shead", name));
				for (const [label, get, mark] of rows) {
					const val = v ? get(ship, v) : undefined;
					const row = el("div", "hud-srow");
					const box = el("span", "hud-value", num(val));
					if (mark === "neg" && Number(val) < 0) box.classList.add("neg");
					row.append(el("span", "hud-slabel", label), box);
					g.append(row);
				}
				if (name === "Ship" && ship && ship.ship_type) g.append(el("div", "hud-stype", ship.ship_type));
				side.append(g);
			}
			if (!ship) side.append(el("div", "hud-snote", "Filled in as the game shows your ship."));
			if (v && !v.offline) side.append(this.port(v.port));
			return side;
		}

		// port is the Port group under Ship: the port here (View.port,
		// what portpanel.js draws beside the terminal in other layouts),
		// a row a product with its % and B or S, the rest on hover.
		port(p) {
			const g = el("div", "hud-sgroup hud-port");
			g.append(el("div", "hud-shead", "Port"));
			if (!p) { g.append(el("div", "hud-snote", "No port here.")); return g; }
			g.append(el("div", "hud-stype hud-pname", p.name || "Port"));
			g.append(el("div", "hud-pclass", "Class " + p.class + (p.kind ? " · " + p.kind : "")));
			for (const x of Array.isArray(p.products) ? p.products : []) {
				const row = el("div", "hud-srow");
				const box = el("span", "hud-value", (x.status === "Buying" ? "B " : "S ") + x.percent + "%");
				row.title = window.TwPortPanel.line(x);
				row.append(el("span", "hud-slabel", x.product), box);
				g.append(row);
			}
			if (p.seen) g.append(el("div", "hud-snote", p.seen));
			if (p.trades) g.title = p.trades;
			return g;
		}

		main(v) {
			const h = this.h;
			const main = el("div", "hud-main");
			if (v && v.running && !v.offline) main.append(this.running(v.running));
			else if (v && v.note) main.append(el("div", "hud-note", v.note));
			for (const s of sectionsOf(v)) {
				const id = sectionID(s);
				const g = el("fieldset", "hud-group hud-" + (id || "other"));
				g.append(el("legend", "", s.title));
				// The menu bar's sections show here only to ask an item's
				// questions, picked from a menu or by its key.
				if (menuOf(s)) {
					const it = (s.items || []).find((i) => this.isAsking(i));
					if (it) { g.append(this.ask(it)); main.append(g); }
					continue;
				}
				if (id === "pairs" || id === "planets") this.list(g, s, v);
				else this.buttons(g, s, v, id === "here");
				main.append(g);
			}
			if (!v) main.append(el("p", "hud-wait", "The helper starts when the game does."));
			else if (v.offline) main.append(el("p", "hud-wait", "Helper off: not in a call."));
			return main;
		}

		// running is the errand's box: what, how far, a segmented bar and
		// Stop. Esc stops too (assist.js).
		running(r) {
			const h = this.h;
			const g = el("fieldset", "hud-group hud-running");
			g.append(el("legend", "", "Running"), el("div", "hud-rlabel", r.label));
			if (r.progress) g.append(el("div", "hud-rprogress", r.progress));
			const bar = el("div", "hud-bar");
			const p = progressOf(r.progress);
			if (p === null) bar.classList.add("busy");
			const on = p === null ? 0 : Math.round(p * SEGMENTS);
			for (let i = 0; i < SEGMENTS; i++) bar.append(el("span", i < on ? "on" : ""));
			// One Stop button for the life of the layout: views come many
			// times a second while an errand runs, and a button replaced
			// between mouse down and up never gets its click.
			if (!this.stopBtn) {
				this.stopBtn = el("button", "hud-btn hud-stop");
				this.stopBtn.type = "button";
				this.stopBtn.addEventListener("click", () => h.stop());
			}
			const stop = this.stopBtn;
			stop.textContent = r.stopping ? "Stopping…" : "Stop (Esc)";
			stop.disabled = !!r.stopping;
			g.append(bar, stop);
			return g;
		}

		// buttons draws a section as push buttons: full width with their
		// detail for "here", a wrapping row for the rest.
		buttons(g, s, v, wide) {
			const row = el("div", wide ? "hud-stack" : "hud-row");
			g.append(row);
			for (const it of s.items || []) {
				const b = this.button(it, v);
				if (wide && it.detail) b.append(el("span", "hud-detail", it.detail));
				else if (it.detail) b.title = it.detail + " (Alt+" + it.key + ")";
				window.TwTip.attach(b, it.more);
				row.append(b);
				if (this.isAsking(it) && !isLong(it)) g.append(this.ask(it));
			}
		}

		// list draws pairs or planets as rows with columns: key, label,
		// then the detail split at " · " (goods, hops).
		list(g, s, v) {
			const t = el("div", "hud-list");
			g.append(t);
			for (const it of s.items || []) {
				const r = el("button", "hud-lrow");
				r.type = "button";
				r.disabled = !usable(v, it);
				r.title = "Alt+" + it.key;
				const parts = (it.detail || "").split(" · ");
				r.append(el("span", "hud-key", it.key), el("span", "hud-lname", it.label),
					el("span", "hud-lgoods", parts[0] || ""), el("span", "hud-lhops", parts.slice(1).join(" · ")));
				r.addEventListener("click", () => this.h.choose(it));
				window.TwTip.attach(r, it.more);
				if (this.isAsking(it)) r.classList.add("sel");
				t.append(r);
				if (this.isAsking(it)) t.append(this.ask(it));
			}
		}

		// button is an item's push button, its key shown as an accelerator:
		// underlined in the label when the label has the letter.
		button(it, v) {
			const b = el("button", "hud-btn hud-item");
			b.type = "button";
			b.disabled = !usable(v, it);
			b.title = "Alt+" + it.key;
			const head = el("span", "hud-head");
			head.append(el("span", "hud-key", it.key));
			const label = el("span", "hud-label");
			const key = String(it.key || "");
			const at = /^[A-Za-z]$/.test(key) ? it.label.toUpperCase().indexOf(key.toUpperCase()) : -1;
			if (at >= 0) {
				b.classList.add("has-acc");
				label.append(it.label.slice(0, at), el("span", "hud-acc", it.label[at]), it.label.slice(at + 1));
			} else {
				label.textContent = it.label;
			}
			head.append(label);
			b.append(head);
			b.addEventListener("click", () => this.h.choose(it));
			if (this.isAsking(it)) b.classList.add("sel");
			return b;
		}

		// isAsking: ids may repeat (explore from here and in commands);
		// keys are unique per View.
		isAsking(it) {
			const a = this.h.asking;
			return !!(a && a.item.id === it.id && a.item.key === it.key);
		}

		// ask is the question form, a small dialog: a field per question
		// (a list where it has choices), the default filled in; Run and
		// Cancel. Kept across renders so a View doesn't wipe the typing.
		ask(it) {
			const id = it.id + "/" + it.key;
			if (this.form && this.form.id === id) return this.form.node;
			const h = this.h;
			const f = el("form", "hud-ask");
			f.append(el("div", "hud-asktitle", it.label));
			const fields = el("div", "hud-fields");
			const inputs = asksOf(it).map((a) => {
				let input;
				if (Array.isArray(a.choices) && a.choices.length) {
					input = el("select");
					for (const c of a.choices) {
						const o = el("option", "", c);
						o.value = c;
						input.append(o);
					}
					if (a.default) input.value = a.default;
				} else if (a.long) {
					// The player's own words: Enter runs, Shift+Enter breaks.
					input = el("textarea", "hud-long");
					input.rows = 6;
					input.value = a.default || "";
					input.addEventListener("keydown", (e) => {
						if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); f.requestSubmit(); }
					});
				} else {
					input = el("input");
					input.inputMode = "numeric";
					input.autocomplete = "off";
					input.size = 7;
					input.value = a.default || "";
				}
				const label = el("label", "hud-field");
				label.append(el("span", "", a.prompt), input);
				fields.append(label);
				return input;
			});
			// A choice that ends the questions hides the ones after it.
			const qs = asksOf(it);
			const sync = () => {
				let ended = false;
				inputs.forEach((inp, i) => {
					inp.closest("label").hidden = ended;
					if (endsOn(qs[i], inp.value.trim())) ended = true;
				});
			};
			for (const inp of inputs) inp.addEventListener("change", sync);
			sync();
			const btns = el("div", "hud-askbtns");
			const ok = el("button", "hud-btn hud-default", isLong(it) ? "Send to Claude" : it.anytime ? "OK" : "Run");
			ok.type = "submit";
			const cancel = el("button", "hud-btn", "Cancel");
			cancel.type = "button";
			cancel.addEventListener("click", () => h.cancel());
			btns.append(ok, cancel);
			// A note goes with some items' questions (what goes to Claude).
			f.append(fields);
			if (it.note) f.append(el("div", "hud-asknote", it.note));
			f.append(btns);
			f.addEventListener("submit", (e) => {
				e.preventDefault();
				const answers = inputs.map((i) => i.value.trim());
				const asks = asksOf(it);
				const end = answers.findIndex((x, i) => endsOn(asks[i], x));
				h.run(it, end >= 0 ? answers.slice(0, end + 1) : answers);
			});
			f.addEventListener("keydown", (e) => {
				if (e.key === "Escape") { e.preventDefault(); h.cancel(); }
			});
			this.form = { id, node: f };
			return f;
		}

		// report is the pane of read-only results, shown until the next
		// action or its close button.
		report(r) {
			const h = this.h;
			const g = el("div", "hud-report");
			const head = el("div", "hud-rtitle");
			const close = el("button", "hud-btn hud-close", "×");
			close.type = "button";
			close.title = "Close";
			close.setAttribute("aria-label", "Close the report");
			close.addEventListener("click", () => h.closeReport());
			head.append(el("span", "", r.title || "Report"), close);
			g.append(head);
			const cols = Array.isArray(r.columns) ? r.columns : [];
			const rows = reportCells(r);
			const box = el("div", "hud-rbody");
			if (!rows.length) {
				box.append(el("p", "hud-rline", "Nothing to show."));
			} else if (cols.length > 1 || rows.some((c) => c.length > 1)) {
				const t = el("table", "hud-table");
				if (cols.length) {
					const tr = el("tr");
					for (const c of cols) tr.append(el("th", "", c));
					t.createTHead().append(tr);
				}
				const tb = t.createTBody();
				for (const cells of rows) {
					const tr = el("tr");
					for (const c of cells) tr.append(el("td", "", c));
					tb.append(tr);
				}
				box.append(t);
			} else {
				for (const [line] of rows) box.append(el("div", "hud-rline", line));
			}
			const links = reportLinks(r, "hud-rlinks");
			if (links) box.append(links);
			g.append(box);
			return g;
		}

		// termPanes is the terminal window's status line, as a door's
		// bottom line had: where, the turns left, the helper's keys.
		termPanes(v) {
			const ship = v && v.ship;
			const sector = (ship && ship.sector) || (v && v.sector);
			const turns = ship && ship.turns;
			return [
				el("span", "hud-tpane hud-tbrand status-bar-field", "TW Kelvin"),
				el("span", "hud-tpane status-bar-field", "Sector " + (sector || "-")),
				el("span", "hud-tpane status-bar-field", "Turns " + (turns === undefined || turns === null ? "-" : num(turns))),
				el("span", "hud-tpane hud-thint status-bar-field", v && v.running ? "Esc stops the helper" : "Alt+key: helper"),
			];
		}

		// status is the bar of sunken panes along the window's foot. A
		// long message wraps; a Note is also in the main pane.
		status(v) {
			const bar = el("div", "hud-status");
			const text = message(v);
			const msg = el("span", "hud-pane hud-msg", text);
			msg.title = text;
			if (v && v.running) msg.classList.add("busy");
			bar.append(msg, el("span", "hud-pane", "Sector: " + (v && v.sector ? v.sector : "-")));
			const set = settings(v);
			if (set) bar.append(el("span", "hud-pane", set));
			return bar;
		}
	}

	// The status line under the terminal would repeat the status bar.
	HudLayout.statusLine = false;
	HudLayout.skins = ["win95", "bbs", "lcars"];

	(window.TwHelperLayouts ||= {}).hud = HudLayout;
})();
