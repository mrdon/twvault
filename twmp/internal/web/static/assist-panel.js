// The "panel" layout for the built-in helper (assist.js is the
// controller). A helper window beside the terminal, after the Windows-era
// helpers (docs/swath-reference.md) but in our own words: a title bar; a
// sidebar of the player's ship (view.ship, from the game's own status
// display); the View's sections as button groups, the port pairs and
// planets as a compact list with columns; the question form; the report
// pane; and a status bar of panes (message, sector, errand, settings).
//
// One DOM for every skin: the skin is a class on the root (skin-windows,
// skin-bbs, see skin-*.css) and the --hs-* variables it sets. Keys stay
// the game's, except Alt+<key> (ESC then the key, as a terminal sends
// it), which picks an item as an accelerator did in a Windows menu.
(function () {
	"use strict";
	const { el, asksOf, sectionsOf, reportCells } = window.TwHelperKit;
	const ESC = "\x1b";
	const SEGMENTS = 20; // blocks in the progress bar

	// Sections before the core gave them ids are known by their titles.
	const TITLE_IDS = { "From here": "here", "Port pairs you know": "pairs", "Commands": "commands" };
	function sectionID(s) { return s.id || TITLE_IDS[s.title] || ""; }

	// num formats a sidebar value; one of seven digits or more is shown
	// in thousands, as the old helpers did ("-1609K"), so it fits its box.
	function num(n) {
		if (n === undefined || n === null || n === "") return "-";
		const v = Number(n);
		if (!Number.isFinite(v)) return String(n);
		if (Math.abs(v) >= 1000000) return Math.round(v / 1000).toLocaleString() + "K";
		return v.toLocaleString();
	}

	// cargo reads one product from view.ship.cargo, whichever spelling.
	function cargo(s, ...names) {
		const c = s && s.cargo;
		if (!c || typeof c !== "object") return undefined;
		for (const n of names) if (c[n] !== undefined) return c[n];
		return undefined;
	}

	// The sidebar: three groups of label/value rows. A value function
	// takes (ship, view); "neg" marks a value drawn red below zero.
	const SIDE = [
		["Trader", [
			["Sector", (s, v) => (s && s.sector) || v.sector],
			["Turns", (s) => s && s.turns],
			["Exper.", (s) => s && s.experience],
			["Align.", (s) => s && s.alignment, "neg"],
			["Credits", (s) => s && s.credits],
		]],
		["Holds", [
			["Total", (s) => s && s.holds],
			["Fuel Ore", (s) => cargo(s, "fuel_ore", "ore", "fuel")],
			["Organics", (s) => cargo(s, "organics", "org")],
			["Equip.", (s) => cargo(s, "equipment", "equ")],
			["Colonists", (s) => (s && s.colonists !== undefined ? s.colonists : cargo(s, "colonists"))],
			["Empty", (s) => s && s.holds_empty],
		]],
		["Ship", [
			["Fighters", (s) => s && s.fighters],
			["Shields", (s) => s && s.shields],
		]],
	];

	// progressOf reads "3 of 10" out of an errand's progress, for the bar.
	function progressOf(text) {
		const m = /(\d[\d,]*)\s+of\s+(\d[\d,]*)/.exec(text || "");
		if (!m) return null;
		const done = Number(m[1].replace(/,/g, "")), all = Number(m[2].replace(/,/g, ""));
		return all > 0 ? Math.min(1, done / all) : null;
	}

	// message is the status bar's first pane.
	function message(v) {
		if (!v) return "Waiting for the game";
		if (v.offline) return "Helper off: not in a call.";
		if (v.running) return v.running.label + (v.running.progress ? ": " + v.running.progress : "") +
			(v.running.stopping ? ". Stopping after this step." : "");
		if (v.note) return v.note;
		return v.ready ? "Ready" : "Waiting for the command prompt";
	}

	// settings is the status bar's settings pane: "Keep 9,218 · best".
	function settings(v) {
		const s = v && v.settings;
		if (!s) return "";
		const out = [];
		if (Number(s.keep) > 0) out.push("Keep " + Number(s.keep).toLocaleString());
		if (s.haggle) out.push((out.length ? "" : "Haggle ") + s.haggle);
		return out.join(" · ");
	}

	// refit lets the terminal pick its font size for its new width
	// (play.js fits on resize).
	function refit() { requestAnimationFrame(() => window.dispatchEvent(new Event("resize"))); }

	class PanelLayout {
		constructor(h, { area }) {
			this.h = h;
			this.area = area;
			this.form = null; // the open question form, kept across renders
			this.stopBtn = null; // made on first use, kept across renders
			this.root = el("aside", "assist-panel");
			this.root.setAttribute("aria-label", "Helper");
			this.root.hidden = true;
			area.append(this.root);
		}

		mount() {
			this.root.hidden = false;
			this.area.classList.add("withpanel");
			refit();
		}
		unmount() {
			this.root.hidden = true;
			this.area.classList.remove("withpanel");
			this.form = null;
			refit();
		}
		roots() { return [this.root]; }
		focusAsk() {
			const f = this.form && this.form.node.querySelector("input, select");
			if (f) { f.focus(); if (f.select) f.select(); }
		}

		// key: Alt+<item key> picks the item; Esc closes an open question.
		// Everything else is the game's.
		key(data) {
			const h = this.h, v = h.view;
			if (h.asking && data === ESC) { h.cancel(); return true; }
			const m = /^\x1b([0-9A-Za-z])$/.exec(data);
			if (!m || !v || !v.ready) return false;
			const want = m[1].toUpperCase();
			for (const s of sectionsOf(v)) {
				for (const it of s.items || []) {
					if (String(it.key).toUpperCase() === want) { h.choose(it); return true; }
				}
			}
			return false;
		}

		render() {
			const h = this.h, v = h.view;
			const focused = this.form && this.form.node.contains(document.activeElement) ? document.activeElement : null;
			if (!h.asking) this.form = null;
			const body = el("div", "ap-body");
			body.append(this.side(v), this.main(v));
			this.root.replaceChildren(this.title(v), body, this.status(v));
			if (focused && this.form && this.form.node.contains(focused)) focused.focus();
		}

		title(v) {
			const t = el("div", "ap-title");
			t.append(el("span", "ap-title-text", "Kelvin Helper"),
				el("span", "ap-title-sector", v && v.sector ? "Sector " + v.sector : ""));
			return t;
		}

		side(v) {
			const ship = v && v.ship;
			const side = el("div", "ap-side");
			for (const [name, rows] of SIDE) {
				const g = el("div", "ap-sgroup");
				g.append(el("div", "ap-shead", name));
				for (const [label, get, mark] of rows) {
					const val = v ? get(ship, v) : undefined;
					const row = el("div", "ap-srow");
					const box = el("span", "ap-value", num(val));
					if (mark === "neg" && Number(val) < 0) box.classList.add("neg");
					row.append(el("span", "ap-slabel", label), box);
					g.append(row);
				}
				if (name === "Ship" && ship && ship.ship_type) g.append(el("div", "ap-stype", ship.ship_type));
				side.append(g);
			}
			if (!ship) side.append(el("div", "ap-snote", "Filled in as the game shows your ship."));
			return side;
		}

		main(v) {
			const h = this.h;
			const main = el("div", "ap-main");
			if (v && v.running && !v.offline) main.append(this.running(v.running));
			else if (v && v.note) main.append(el("div", "ap-note", v.note));
			if (v && v.report && h.reportOpen) main.append(this.report(v.report));
			for (const s of sectionsOf(v)) {
				const id = sectionID(s);
				const g = el("fieldset", "ap-group ap-" + (id || "other"));
				g.append(el("legend", "", s.title));
				if (id === "pairs" || id === "planets") this.list(g, s, v);
				else this.buttons(g, s, v, id === "here");
				main.append(g);
			}
			if (!v) main.append(el("p", "ap-wait", "The helper starts when the game does."));
			else if (v.offline) main.append(el("p", "ap-wait", "Helper off: not in a call."));
			return main;
		}

		// running is the errand's box: what, how far, a segmented bar and
		// Stop. Esc stops too (assist.js).
		running(r) {
			const h = this.h;
			const g = el("fieldset", "ap-group ap-running");
			g.append(el("legend", "", "Running"), el("div", "ap-rlabel", r.label));
			if (r.progress) g.append(el("div", "ap-rprogress", r.progress));
			const bar = el("div", "ap-bar");
			const p = progressOf(r.progress);
			if (p === null) bar.classList.add("busy");
			const on = p === null ? 0 : Math.round(p * SEGMENTS);
			for (let i = 0; i < SEGMENTS; i++) bar.append(el("span", i < on ? "on" : ""));
			// One Stop button for the life of the layout: views come many
			// times a second while an errand runs, and a button replaced
			// between mouse down and up never gets its click.
			if (!this.stopBtn) {
				this.stopBtn = el("button", "ap-btn ap-stop");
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
			const row = el("div", wide ? "ap-stack" : "ap-row");
			g.append(row);
			for (const it of s.items || []) {
				const b = this.button(it, v);
				if (wide && it.detail) b.append(el("span", "ap-detail", it.detail));
				else if (it.detail) b.title = it.detail + " (Alt+" + it.key + ")";
				row.append(b);
				if (this.isAsking(it)) g.append(this.ask(it));
			}
		}

		// list draws pairs or planets as rows with columns: key, label,
		// then the detail split at " · " (goods, hops).
		list(g, s, v) {
			const t = el("div", "ap-list");
			g.append(t);
			for (const it of s.items || []) {
				const r = el("button", "ap-lrow");
				r.type = "button";
				r.disabled = !(v && v.ready);
				r.title = "Alt+" + it.key;
				const parts = (it.detail || "").split(" · ");
				r.append(el("span", "ap-key", it.key), el("span", "ap-lname", it.label),
					el("span", "ap-lgoods", parts[0] || ""), el("span", "ap-lhops", parts.slice(1).join(" · ")));
				r.addEventListener("click", () => this.h.choose(it));
				if (this.isAsking(it)) r.classList.add("sel");
				t.append(r);
				if (this.isAsking(it)) t.append(this.ask(it));
			}
		}

		// button is an item's push button, its key shown as an accelerator:
		// underlined in the label when the label has the letter.
		button(it, v) {
			const b = el("button", "ap-btn ap-item");
			b.type = "button";
			b.disabled = !(v && v.ready);
			b.title = "Alt+" + it.key;
			const head = el("span", "ap-head");
			head.append(el("span", "ap-key", it.key));
			const label = el("span", "ap-label");
			const key = String(it.key || "");
			const at = /^[A-Za-z]$/.test(key) ? it.label.toUpperCase().indexOf(key.toUpperCase()) : -1;
			if (at >= 0) {
				b.classList.add("has-acc");
				label.append(it.label.slice(0, at), el("span", "ap-acc", it.label[at]), it.label.slice(at + 1));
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

		// ask is the question form, drawn as a small dialog: a field per
		// question (a list where the answer must be one of its choices),
		// pre-filled with the default; Run and Cancel. Kept across renders
		// so a new View doesn't wipe what is being typed.
		ask(it) {
			const id = it.id + "/" + it.key;
			if (this.form && this.form.id === id) return this.form.node;
			const h = this.h;
			const f = el("form", "ap-ask");
			f.append(el("div", "ap-asktitle", it.label));
			const fields = el("div", "ap-fields");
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
				} else {
					input = el("input");
					input.inputMode = "numeric";
					input.autocomplete = "off";
					input.size = 7;
					input.value = a.default || "";
				}
				const label = el("label", "ap-field");
				label.append(el("span", "", a.prompt), input);
				fields.append(label);
				return input;
			});
			const btns = el("div", "ap-askbtns");
			const ok = el("button", "ap-btn ap-default", "Run");
			ok.type = "submit";
			const cancel = el("button", "ap-btn", "Cancel");
			cancel.type = "button";
			cancel.addEventListener("click", () => h.cancel());
			btns.append(ok, cancel);
			f.append(fields, btns);
			f.addEventListener("submit", (e) => {
				e.preventDefault();
				h.run(it, inputs.map((i) => i.value.trim()));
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
			const g = el("div", "ap-report");
			const head = el("div", "ap-rtitle");
			const close = el("button", "ap-btn ap-close", "×");
			close.type = "button";
			close.title = "Close";
			close.setAttribute("aria-label", "Close the report");
			close.addEventListener("click", () => h.closeReport());
			head.append(el("span", "", r.title || "Report"), close);
			g.append(head);
			const cols = Array.isArray(r.columns) ? r.columns : [];
			const rows = reportCells(r);
			const box = el("div", "ap-rbody");
			if (!rows.length) {
				box.append(el("p", "ap-rline", "Nothing to show."));
			} else if (cols.length > 1 || rows.some((c) => c.length > 1)) {
				const t = el("table", "ap-table");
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
				for (const [line] of rows) box.append(el("div", "ap-rline", line));
			}
			g.append(box);
			return g;
		}

		// status is the bar of sunken panes along the window's foot.
		// One line: a message too long for its pane ends in "…" and shows
		// whole as the pane's tooltip; a Note is also in the main pane.
		status(v) {
			const bar = el("div", "ap-status");
			const text = message(v);
			const msg = el("span", "ap-pane ap-msg", text);
			msg.title = text;
			if (v && v.running) msg.classList.add("busy");
			bar.append(msg, el("span", "ap-pane", "Sector: " + (v && v.sector ? v.sector : "-")));
			const set = settings(v);
			if (set) bar.append(el("span", "ap-pane", set));
			return bar;
		}
	}

	// The status line under the terminal would repeat the status bar.
	PanelLayout.statusLine = false;
	PanelLayout.skins = ["windows", "bbs"];

	(window.TwHelperLayouts ||= {}).panel = PanelLayout;
})();
