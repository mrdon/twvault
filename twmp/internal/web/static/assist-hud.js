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
	const { el, sectionsOf, usable, reportCells, reportLinks } = window.TwHelperKit;
	// isLong: an item asks for the player's own words (opens large).
	const isLong = (it) => window.TwHudBig.isLong(it);
	// FEW_PAIRS is how many pairs the panel lists before "More".
	const FEW_PAIRS = 3;
	const { ESC, SEGMENTS, isAction, onBar, starLabel, num, SIDE, progressOf, message, settings, refit } = window.TwHud;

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
			// What is too much for the panes opens large (assist-hud-big.js).
			this.big = new window.TwHudBig(this);
			this.pairsOpen = false; // the pair list shows all, not the first few
			// The bar's kinds fold to their header (assist-hud-groups.js);
			// focus stays on the header's button as it is drawn again.
			this.groups = new window.TwHelperGroups((id) => {
				this.h.render();
				const b = this.menu.querySelector(".hud-group.hud-k-" + id + " .hud-gtoggle");
				if (b) b.focus();
			});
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
			this.big.mount();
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
			this.big.unmount();
			this.area.classList.remove("withhud", "hud-reporting");
			this.area.style.removeProperty("--term-reserve");
			this.reporting = false;
			this.form = null;
			refit();
		}
		panes() { return [this.stats, this.menu, this.reportBox]; }
		// The skin goes on the play area as well, so it can frame the
		// terminal, and on the page around it (assist-hud.css, :has).
		roots() { return [...this.panes(), this.area, this.menubar.node, this.menubar.dialog, this.big.node]; }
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
			const big = this.big.render(v);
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

		// note is how the last errand ended, with × to put it away: it
		// stays in the status bar, and the next note shows again.
		note(text) {
			const n = el("div", "hud-note");
			const x = el("button", "hud-noteclose", "×");
			x.type = "button";
			x.title = "Dismiss (it stays in the status bar)";
			x.setAttribute("aria-label", "Dismiss");
			x.addEventListener("click", () => { this.noteGone = text; this.h.render(); });
			n.append(x, document.createTextNode(text));
			return n;
		}

		main(v) {
			const h = this.h;
			const main = el("div", "hud-main");
			if (v && v.running && !v.offline) main.append(this.running(v.running));
			else if (v && v.note && v.note !== this.noteGone) main.append(this.note(v.note));
			// Reports and settings show here only to ask an item's
			// questions, picked from a menu or by its key.
			for (const s of sectionsOf(v)) {
				const it = isAction(s) ? null : (s.items || []).find((x) => this.isAsking(x));
				if (!it) continue;
				const g = el("fieldset", "hud-group hud-ask");
				g.append(el("legend", "", s.title), this.ask(it));
				main.append(g);
			}
			// The actions bar: the starred and pinned actions by kind
			// (Trade, Move, Fight...), each once (explore is in "here" and
			// Commands, a pair in "here" and Pairs), and one picked from
			// the Game menu while it asks. Kinds with a likely item (what
			// follows from where the ship is) are open; the others fold to
			// their header and a count (assist-hud-groups.js).
			const kinds = window.TwHelperGroups.kinds(v).map((k) => ({
				...k, items: k.items.filter((r) => onBar(r.it) || this.isAsking(r.it)),
			})).filter((k) => k.items.length);
			let any = false;
			for (const k of kinds) {
				const g = el("fieldset", "hud-group hud-k-" + k.id);
				any = true;
				// Open while one of its items is asking, whatever was chosen.
				const asking = k.items.some((r) => this.isAsking(r.it));
				const open = asking || this.groups.isOpen(k, kinds);
				g.append(this.groups.head(k.id, k.title, open, asking, k.items.length));
				g.classList.toggle("folded", !open);
				if (!open) {
					const likely = k.items.filter((r) => r.it.likely).map((r) => r.it);
					if (likely.length) g.append(this.groups.summary(likely));
					main.append(g);
					continue;
				}
				// What follows from here as wide buttons with their detail,
				// the pair and planet lists as rows, the rest in a row.
				const from = (r, ids) => ids.includes(r.from);
				const part = (rs) => ({ items: rs.map((r) => r.it) });
				const here = k.items.filter((r) => from(r, ["here"]));
				const lists = k.items.filter((r) => from(r, ["pairs", "planets"]));
				const rest = k.items.filter((r) => !from(r, ["here", "pairs", "planets"]));
				if (here.length) this.buttons(g, part(here), v, true);
				if (lists.length) this.list(g, part(lists), v, k.id === "trade" ? FEW_PAIRS : 0);
				if (rest.length) this.buttons(g, part(rest), v, false);
				main.append(g);
			}
			if (v && !v.offline && !any) main.append(el("p", "hud-wait", "Star (\u2606) actions in the Game menu to keep them here."));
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
				else if (it.detail) b.title = it.detail + (it.key ? " (Alt+" + it.key + ")" : "");
				window.TwTip.attach(b, it.more);
				// The star sits beside the button: a button can't hold one.
				const cell = el("div", "hud-cell");
				cell.append(b, this.star(it));
				row.append(cell);
				if (this.isAsking(it) && !isLong(it)) g.append(this.ask(it));
			}
		}

		// list draws pairs or planets as rows with columns: key, label,
		// then the detail split at " · " (goods, hops), and its star.
		// few: show that many, then a toggle for the rest (0: all); the
		// one being asked shows either way.
		list(g, s, v, few) {
			const t = el("div", "hud-list");
			g.append(t);
			const all = s.items || [];
			const shown = few && !this.pairsOpen && all.length > few ?
				all.filter((it, i) => i < few || this.isAsking(it)) : all;
			for (const it of shown) {
				const r = el("button", "hud-lrow");
				r.type = "button";
				r.disabled = !usable(v, it);
				if (it.key) r.title = "Alt+" + it.key;
				const parts = (it.detail || "").split(" · ");
				// The key column keeps its place, empty for a keyless item,
				// so the rows' columns still line up.
				r.append(el("span", "hud-key", it.key || ""), el("span", "hud-lname", it.label),
					el("span", "hud-lgoods", parts[0] || ""), el("span", "hud-lhops", parts.slice(1).join(" · ")));
				r.addEventListener("click", () => this.h.choose(it));
				window.TwTip.attach(r, it.more);
				if (this.isAsking(it)) r.classList.add("sel");
				t.append(r, this.star(it));
				if (this.isAsking(it)) t.append(this.ask(it));
			}
			if (few && all.length > few) {
				const more = el("button", "hud-btn hud-more", this.pairsOpen ? "Fewer" : "More (" + (all.length - few) + ")");
				more.type = "button";
				more.addEventListener("click", () => { this.pairsOpen = !this.pairsOpen; this.h.render(); });
				g.append(more);
			}
		}

		// button is an item's push button, its key shown as an accelerator:
		// underlined in the label when the label has the letter. An item
		// with no key is a plain button, picked by click only.
		button(it, v) {
			const b = el("button", "hud-btn hud-item");
			b.type = "button";
			b.disabled = !usable(v, it);
			if (it.key) b.title = "Alt+" + it.key;
			const head = el("span", "hud-head");
			if (it.key) head.append(el("span", "hud-key", it.key));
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

		// star is an item's star toggle. It works whether or not the item
		// can run now (starring sends the game nothing), so it is never
		// disabled.
		star(it) {
			const b = el("button", "hud-btn hud-star" + (it.starred ? " on" : ""), it.starred ? "\u2605" : "\u2606");
			b.type = "button";
			b.title = starLabel(it);
			b.setAttribute("aria-label", starLabel(it));
			b.setAttribute("aria-pressed", String(!!it.starred));
			b.addEventListener("click", () => this.h.star(it, !it.starred));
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
			this.form = { id, node: window.TwHudAsk(this.h, it) };
			return this.form.node;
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
