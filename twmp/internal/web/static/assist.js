// The built-in helper's front end. The server's helper (twmp/internal/
// assist) is a client of the game: it sends a View (what can be run and
// with which keys) as "assist:" text frames and takes an Input back.
// This file is the controller every layout shares; it only turns views,
// keys and clicks into inputs. How it looks is two choices, both the
// browser's (localStorage), never the server's:
//
//   layout  command  TWX Proxy's way: a status line until "$" opens a
//                    menu over the terminal, in the game's colours.
//           panel    a helper window beside the terminal, every item a
//                    button.
//           minimal  buttons for the "here" section only, and Stop.
//           off      the status line alone; keys all go to the game.
//   skin    windows, bbs: a class (skin-<name>) on the layout's root
//           elements, so skins are pure CSS (skin-<name>.css).
//
// Layout interface. A layout file registers a class in
// window.TwHelperLayouts[name]:
//
//   new Layout(h, {area, crt, bar})  h is this controller; area the
//                       play area, crt the terminal's box, bar the
//                       status line. Build the DOM here, hidden.
//   mount(), unmount()  show and hide it (the controller swaps layouts).
//   render()            draw h.view and the state below; called on every
//                       View and every state change.
//   roots()             optional: the elements that take the skin
//                       class. Without it no skin applies.
//   key(data)           optional: a key the terminal would send the game
//                       while no errand runs; return true to keep it
//                       from the game. Without it every key goes there.
//   focusAsk()          optional: focus the question being asked.
//   static skins        optional: the skins it can wear, its default
//                       first; none (or empty) hides the skin picker.
//   static statusLine   optional: false hides the status line under the
//                       terminal (minimal; a panel with its own bar).
//
// State a layout reads: h.view (the View, or null); h.asking ({item,
// asks, i, answers, answer} while an item's questions are put: i is the
// current one, answer what is typed so far); h.busy() (an errand runs,
// or a Run is sent and no View shows it yet: offer Stop, not items);
// h.reportOpen (a new Report waits to be read: command shows it until a
// key). When the call ends h.view is {ready: false, offline: true}. Calls: h.choose(item)
// (asks its questions, or runs it), h.run(item, answers),
// h.runDefaults(item), h.cancel(), h.stop(), h.askKey(data) (the shared
// one-question-at-a-time typing), h.closeReport(). Shared helpers are in
// window.TwHelperKit.
//
// Shared rules: while an errand runs no key reaches the game and Esc
// stops it, in every layout (spec C3). Fields the core may not send yet
// (section ids, asks, choices, report, settings) are read defensively.
(function () {
	"use strict";

	const LAYOUTS = ["command", "panel", "minimal", "off"];
	const LABELS = { command: "$ command", panel: "Panel", minimal: "Minimal", off: "Off" };
	const SKINS = ["windows", "bbs"];
	const SKIN_LABELS = { windows: "Windows", bbs: "BBS" };
	const KEY_LAYOUT = "twmp.helperLayout";
	const KEY_SKIN = "twmp.helperSkin."; // + layout: each keeps its own
	const KEY_OLD = "twmp.helperTheme"; // before layouts and skins
	const ESC = "\x1b";

	function el(tag, cls, text) {
		const e = document.createElement(tag);
		if (cls) e.className = cls;
		if (text !== undefined) e.textContent = text;
		return e;
	}

	// asksOf is an item's questions in order; the older View had one Ask.
	function asksOf(it) {
		if (Array.isArray(it.asks)) return it.asks;
		return it.ask ? [it.ask] : [];
	}

	function sectionsOf(v) {
		return v && Array.isArray(v.sections) ? v.sections : [];
	}

	function items(v) {
		return sectionsOf(v).flatMap((s) => s.items || []);
	}

	// section finds a section by id; before ids, "here" was the section
	// titled "From here".
	function section(v, id) {
		const ss = sectionsOf(v);
		return ss.find((s) => s.id === id) ||
			(id === "here" ? ss.find((s) => !s.id && s.title === "From here") : undefined);
	}

	// settingsText echoes the helper's settings ("keeping 5 turns, haggle
	// best"), or "" when the core sends none.
	function settingsText(v) {
		const s = v && v.settings;
		if (!s) return "";
		const out = [];
		if (s.keep) out.push("keeping " + s.keep + (Number(s.keep) === 1 ? " turn" : " turns"));
		if (s.haggle) out.push("haggle " + s.haggle);
		return out.join(", ");
	}

	// statusText is the status line: the errand under way, the last
	// Note, or whether the helper can run things now (readyText).
	function statusText(v, readyText) {
		if (!v) return "Helper: waiting for the game.";
		if (v.offline) return "Helper off: not in a call.";
		if (v.running) {
			const s = v.running.label + (v.running.progress ? ": " + v.running.progress : "");
			return s + (v.running.stopping ? ". Stopping after this step." : ". Press Esc to stop.");
		}
		if (v.note) return v.note;
		if (!v.ready) return "Helper: waiting for the command prompt.";
		const set = settingsText(v);
		return (readyText || "Helper ready.") + (set ? " (" + set + ")" : "");
	}

	// reportCells splits a Report into rows of cells. A row may be a list
	// of cells or a string; a string is split on tabs when the report has
	// columns, else it is one cell.
	function reportCells(r) {
		const cols = Array.isArray(r.columns) ? r.columns : [];
		return (r.rows || []).map((row) => {
			if (Array.isArray(row)) return row.map(String);
			const s = String(row);
			return cols.length > 1 && s.includes("\t") ? s.split("\t") : [s];
		});
	}

	function load(key) {
		try { return localStorage.getItem(key); } catch { return null; } // private mode
	}
	function save(key, value) {
		try { localStorage.setItem(key, value); } catch { /* private mode */ }
	}

	// migrate renames the single theme choice older pages kept: menu
	// became command, window panel (in the windows skin), buttons minimal.
	function migrate() {
		const old = load(KEY_OLD);
		if (old === null) return;
		const to = { menu: "command", window: "panel", buttons: "minimal", off: "off" }[old];
		if (to && load(KEY_LAYOUT) === null) save(KEY_LAYOUT, to);
		if (old === "window" && load(KEY_SKIN + "panel") === null) save(KEY_SKIN + "panel", "windows");
		try { localStorage.removeItem(KEY_OLD); } catch { /* private mode */ }
	}

	class Helper {
		constructor({ send, area, crt, bar, layoutPicker, skinPicker, skinLabel, focusTerm }) {
			this.send = send;
			this.focusTerm = focusTerm;
			this.area = area;
			this.bar = bar;
			this.view = null;
			this.asking = null;
			this.reportOpen = false;
			this.lastReport = "";
			this.pending = null; // {note, report, timer} from run() until a View shows the Run
			// Esc stops an errand wherever focus is (a picker, a panel
			// button); the terminal's own Esc comes through key().
			document.addEventListener("keydown", (e) => {
				if (e.key !== "Escape" || !this.busy() || crt.contains(e.target)) return;
				e.preventDefault();
				this.stop();
			});
			const reg = window.TwHelperLayouts || {};
			this.layouts = { off: null };
			for (const name of LAYOUTS) {
				// A layout listed but not loaded is left out of the picker.
				if (name !== "off" && reg[name]) this.layouts[name] = new reg[name](this, { area, crt, bar });
			}
			this.layoutPicker = layoutPicker;
			this.skinPicker = skinPicker;
			this.skinLabel = skinLabel;
			for (const name of LAYOUTS.filter((n) => n in this.layouts)) {
				const o = el("option", "", LABELS[name]);
				o.value = name;
				layoutPicker.append(o);
			}
			layoutPicker.addEventListener("change", () => { layoutPicker.blur(); this.setLayout(layoutPicker.value); });
			skinPicker.addEventListener("change", () => { skinPicker.blur(); this.setSkin(skinPicker.value); });
			migrate();
			const saved = load(KEY_LAYOUT);
			this.setLayout(saved in this.layouts ? saved : ("command" in this.layouts ? "command" : "off"));
		}

		// skins is what the current layout can wear, its default first.
		skins() {
			const L = this.layout && this.layout.constructor;
			const s = L && Array.isArray(L.skins) ? L.skins : [];
			return s.filter((n) => SKINS.includes(n));
		}

		setLayout(name) {
			if (this.layout) this.layout.unmount();
			if (this.layoutName) this.area.classList.remove("helper-" + this.layoutName);
			this.layoutName = name;
			this.layoutPicker.value = name;
			save(KEY_LAYOUT, name);
			this.layout = this.layouts[name];
			this.area.classList.add("helper-" + name);
			this.asking = null;
			this.reportOpen = false;
			const skins = this.skins();
			this.skinPicker.replaceChildren(...skins.map((s) => {
				const o = el("option", "", SKIN_LABELS[s] || s);
				o.value = s;
				return o;
			}));
			this.skinPicker.disabled = skins.length === 0;
			this.skinLabel.hidden = skins.length === 0;
			this.skin = null;
			if (this.layout) this.layout.mount();
			if (skins.length) {
				const saved = load(KEY_SKIN + name);
				this.setSkin(skins.includes(saved) ? saved : skins[0]);
			}
			const L = this.layout && this.layout.constructor;
			this.bar.hidden = !!(L && L.statusLine === false);
			this.render();
			this.focusTerm();
		}

		setSkin(name) {
			this.skin = name;
			this.skinPicker.value = name;
			save(KEY_SKIN + this.layoutName, name);
			const roots = this.layout && this.layout.roots ? this.layout.roots() : [];
			for (const r of roots) {
				for (const s of SKINS) r.classList.toggle("skin-" + s, s === name);
			}
			this.focusTerm();
		}

		// busy: an errand runs, or a Run is on its way to the core.
		busy() {
			return !!(this.pending || (this.view && this.view.running));
		}

		setView(v) {
			if (this.view && this.view.offline) return; // the call is over
			// The first View that shows the Run (running, a new report or
			// Note) ends pending; a View sent before the core read the Run
			// doesn't.
			const p = this.pending;
			if (p && (v.running || (v.note || "") !== p.note || JSON.stringify(v.report || null) !== p.report)) this.endPending();
			this.view = v;
			if (!v.ready) this.asking = null;
			// A report is new when it differs from the last one: the core
			// clears it on the next Input.
			const r = v.report ? JSON.stringify(v.report) : "";
			if (r !== this.lastReport) this.reportOpen = r !== "";
			this.lastReport = r;
			this.render();
		}

		endPending() {
			if (!this.pending) return;
			clearTimeout(this.pending.timer);
			this.pending = null;
		}

		// offline: the call is over, so nothing can run; every layout
		// draws a View that is not Ready.
		offline() {
			this.endPending();
			this.asking = null;
			this.reportOpen = false;
			const v = this.view || {};
			this.view = { ready: false, offline: true, sector: v.sector, settings: v.settings, ship: v.ship, sections: [] };
			this.render();
		}

		render() {
			this.bar.textContent = this.pending && !(this.view && this.view.running) ? "Helper: starting…" :
				statusText(this.view, this.layoutName === "command" ? "Helper ready: $ for the menu." : "");
			this.bar.classList.toggle("busy", this.busy());
			if (this.layout) this.layout.render();
		}

		// choose puts an item's questions, or runs it if it has none.
		choose(item) {
			if (!this.view || !this.view.ready || this.busy()) return;
			const asks = asksOf(item);
			if (!asks.length) { this.run(item, []); return; }
			this.asking = { item, asks, i: 0, answers: [], answer: "" };
			this.render();
			if (this.layout && this.layout.focusAsk) this.layout.focusAsk();
		}

		// run sends an item with one answer per question ("" takes the
		// default).
		run(item, answers) {
			this.send({ run: item.id, answers: answers || [] });
			// Keys are the helper's from now, not from the first running
			// View: one typed in between would reach the game or the menu.
			// The timer is a backstop should the core never answer.
			const v = this.view || {};
			this.endPending();
			this.pending = { note: v.note || "", report: JSON.stringify(v.report || null),
				timer: setTimeout(() => { this.pending = null; this.render(); }, 3000) };
			this.asking = null;
			this.reportOpen = false;
			this.render();
			this.focusTerm();
		}

		// runDefaults runs an item taking every default (the core's
		// defaults are the player's remembered answers).
		runDefaults(item) {
			this.run(item, asksOf(item).map(() => ""));
		}

		cancel() {
			this.asking = null;
			this.render();
			this.focusTerm();
		}

		closeReport() {
			this.reportOpen = false;
			this.render();
		}

		stop() { this.send({ stop: true }); }

		// askKey is the shared typing of h.asking's questions, one at a
		// time: Enter takes what is typed (or the default) and goes on,
		// Esc backs out with nothing sent, Backspace on an empty answer
		// goes back a question. A question with choices takes a choice's
		// number at once.
		askKey(data) {
			const a = this.asking;
			if (!a) return false;
			const q = a.asks[a.i];
			const choices = Array.isArray(q.choices) ? q.choices : [];
			const next = (answer) => {
				a.answers[a.i] = answer;
				a.answer = "";
				a.i++;
				if (a.i >= a.asks.length) this.run(a.item, a.answers);
				else this.render();
			};
			if (data === ESC) { this.cancel(); return true; }
			if (data === "\r") { next(a.answer); return true; }
			if (data === "\x7f" || data === "\b") {
				if (a.answer) a.answer = a.answer.slice(0, -1);
				else if (a.i > 0) { a.i--; a.answer = a.answers[a.i] || ""; }
				this.render();
				return true;
			}
			if (choices.length) {
				const n = Number(data);
				if (Number.isInteger(n) && n >= 1 && n <= choices.length) next(choices[n - 1]);
				return true;
			}
			if (/^[\x20-\x7e]+$/.test(data)) {
				a.answer = (a.answer + data).slice(0, 12);
				this.render();
			}
			return true;
		}

		// key takes what the terminal would send to the game and says
		// whether the helper used it. While an errand runs the keys are
		// the helper's in every layout: Esc stops it, and stray keys
		// would only confuse the game under it.
		key(data) {
			if (this.busy()) {
				if (data === ESC) this.stop();
				return true;
			}
			return !!(this.layout && this.layout.key && this.layout.key(data));
		}
	}

	window.TwHelper = Helper;
	// What layout files share.
	window.TwHelperKit = { el, statusText, settingsText, items, asksOf, sectionsOf, section, reportCells };
})();
