// The built-in helper's front end. The server's helper (twmp/internal/
// assist) is a client of the game: it sends a View (what can be run and
// with which keys) as "assist:" text frames and takes an Input back.
// This file is the controller every layout shares; it only turns views,
// keys and clicks into inputs. How it looks is two choices, both the
// browser's (localStorage), never the server's:
//
//   layout  classic  the terminal as it is, a thin bar under it (the
//                    "here" items, the Note, the errand and Stop), and
//                    "$" for the whole menu over the terminal, TWX
//                    Proxy's way, in the game's colours.
//           hud      three columns: the ship's stats, the terminal as
//                    large as it fits, the helper's menu (every item a
//                    button); reports open under the terminal.
//           off      the status line alone; keys all go to the game.
//   skin    win95, bbs, lcars: a class (skin-<name>) on the layout's
//           root elements, so skins are pure CSS (skin-<name>.css).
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
//                       terminal (classic and hud have their own).
//
// The terminal's size is play.js's: it fits the font to the terminal's
// box. A layout's CSS may set --term-fill: 1 on the play area to have
// the terminal fill the window's height as well (hud), and
// --term-reserve to keep room under it; a layout that changes either
// dispatches a resize so play.js fits again.
//
// State a layout reads: h.view (the View, or null); h.asking ({item,
// asks, i, answers, answer} while an item's questions are put: i is the
// current one, answer what is typed so far); h.busy() (an errand runs,
// or a Run is sent and no View shows it yet: offer Stop, not items);
// h.reportOpen (a new Report waits to be read: classic shows it until
// a key). When the call ends h.view is {ready: false, offline: true}. Calls: h.choose(item)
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

	const LAYOUTS = ["classic", "hud", "off"];
	const LABELS = { classic: "Classic", hud: "HUD", off: "Off" };
	const SKINS = ["win95", "bbs", "lcars"];
	const SKIN_LABELS = { win95: "Win95", bbs: "BBS", lcars: "LCARS" };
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

	// usable: an item can run now: the View is Ready, or the item sends
	// the game nothing (anytime: reports, settings, writing a script).
	function usable(v, it) {
		return !!(v && !v.offline && (v.ready || (it && it.anytime)));
	}

	// anyUsable: some item can run now, so a menu may open.
	function anyUsable(v) {
		return !!(v && !v.offline && (v.ready || items(v).some((it) => it.anytime)));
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

	// reportLinks is a Report's links (an answer's sources) as a list
	// of links opening in a new tab, or null with none. Only http(s).
	function reportLinks(r, cls) {
		const links = (Array.isArray(r.links) ? r.links : []).filter((l) => /^https?:\/\//.test(String(l.url || "")));
		if (!links.length) return null;
		const box = el("div", cls);
		for (const l of links) {
			const a = el("a", "", l.label || l.url);
			a.href = l.url;
			a.target = "_blank";
			a.rel = "noopener noreferrer";
			box.append(a);
		}
		return box;
	}

	function load(key) {
		try { return localStorage.getItem(key); } catch { return null; } // private mode
	}
	function save(key, value) {
		try { localStorage.setItem(key, value); } catch { /* private mode */ }
	}

	function drop(key) {
		try { localStorage.removeItem(key); } catch { /* private mode */ }
	}

	// migrate renames choices older pages kept. First there was one
	// theme: menu became command, window the hud (in the win95 skin),
	// buttons minimal. Then the hud was "panel" (and its skin "windows"
	// is now "win95"). Then command and minimal became classic, which
	// keeps minimal's skin. A saved skin carries over each time.
	function migrate() {
		const old = load(KEY_OLD);
		if (old !== null) {
			const to = { menu: "classic", window: "hud", buttons: "classic", off: "off" }[old];
			if (to && load(KEY_LAYOUT) === null) save(KEY_LAYOUT, to);
			if (old === "window" && load(KEY_SKIN + "hud") === null) save(KEY_SKIN + "hud", "win95");
			drop(KEY_OLD);
		}
		const layout = load(KEY_LAYOUT);
		if (layout === "panel" || layout === "window") save(KEY_LAYOUT, "hud");
		const panelSkin = load(KEY_SKIN + "panel");
		if (panelSkin !== null) {
			if (load(KEY_SKIN + "hud") === null) save(KEY_SKIN + "hud", panelSkin);
			drop(KEY_SKIN + "panel");
		}
		if (layout === "window" && load(KEY_SKIN + "hud") === null) save(KEY_SKIN + "hud", "win95");
		if (["command", "minimal", "menu", "buttons"].includes(layout)) save(KEY_LAYOUT, "classic");
		const minSkin = load(KEY_SKIN + "minimal");
		if (minSkin !== null && load(KEY_SKIN + "classic") === null) save(KEY_SKIN + "classic", minSkin);
		drop(KEY_SKIN + "minimal");
		drop(KEY_SKIN + "command");
		for (const name of LAYOUTS) {
			if (load(KEY_SKIN + name) === "windows") save(KEY_SKIN + name, "win95");
		}
	}

	// guard runs a layout's step, logging what throws instead of letting
	// it stop the rest (switching layout or skin).
	function guard(f, what) {
		try { f(); } catch (err) { console.error("helper: " + what + " failed", err); }
	}

	// endsOn says whether answer ends the questions (Ask.ends: "No" to
	// "Go blind?" asks no more; the item runs with the answers so far).
	// "" is the question's default.
	function endsOn(q, answer) {
		const a = answer === "" ? ((q && q.default) || "") : answer;
		return !!(q && Array.isArray(q.ends) && q.ends.includes(a));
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
			// Esc stops an errand wherever focus is (a picker, a HUD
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
			this.setLayout(saved in this.layouts ? saved : ("classic" in this.layouts ? "classic" : "off"));
		}

		// skins is what the current layout can wear, its default first.
		skins() {
			const L = this.layout && this.layout.constructor;
			const s = L && Array.isArray(L.skins) ? L.skins : [];
			return s.filter((n) => SKINS.includes(n));
		}

		setLayout(name) {
			// One layout failing to come down or up mustn't stop the
			// switch, or the player is stuck in it (guard).
			if (this.layout) guard(() => this.layout.unmount(), "unmount " + this.layoutName);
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
			if (this.layout) guard(() => this.layout.mount(), "mount " + name);
			if (skins.length) {
				const saved = load(KEY_SKIN + name);
				this.setSkin(skins.includes(saved) ? saved : skins[0]);
			}
			const L = this.layout && this.layout.constructor;
			this.bar.hidden = !!(L && L.statusLine === false);
			guard(() => this.render(), "render " + name);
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
			// A skin may frame the terminal (hud), thicker or thinner than
			// the last: play.js fits it again on resize.
			requestAnimationFrame(() => window.dispatchEvent(new Event("resize")));
			// The layout shows which skin is on (the HUD's Settings menu).
			if (this.view !== undefined) guard(() => this.render(), "render " + name);
			this.focusTerm();
		}

		// snapshot is the helper's state as the page has it, for the
		// feedback box (feedback.js).
		snapshot() {
			const a = this.asking;
			return {
				layout: this.layoutName, skin: this.skin, busy: this.busy(), pending: !!this.pending,
				report_open: this.reportOpen, report: this.view && this.view.report || null,
				asking: a ? { id: a.item.id, key: a.item.key, label: a.item.label, asks: a.asks,
					question: a.i, answers: a.answers, typed: a.answer } : null,
				view: this.view,
			};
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
			if (this.asking && !usable(v, this.asking.item)) this.asking = null;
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
				statusText(this.view, this.layoutName === "classic" ? "Helper ready: $ for the menu." : "");
			this.bar.classList.toggle("busy", this.busy());
			if (this.layout) this.layout.render();
		}

		// choose puts an item's questions, or runs it if it has none.
		choose(item) {
			if (!usable(this.view, item) || this.busy()) return;
			const asks = asksOf(item);
			if (!asks.length) { this.run(item, []); return; }
			this.asking = { item, asks, i: 0, answers: [], answer: "" };
			this.render();
			if (this.layout && this.layout.focusAsk) this.layout.focusAsk();
		}

		// run sends an item with one answer per question ("" takes the
		// default).
		run(item, answers) {
			// Whatever report this Run brings opens, even one the same as
			// the last (the same script read again, Ports twice).
			this.lastReport = "";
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
				const stop = endsOn(a.asks[a.i], answer);
				a.i++;
				if (stop || a.i >= a.asks.length) this.run(a.item, a.answers.slice(0, a.i));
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
	window.TwHelperKit = { el, statusText, settingsText, items, usable, anyUsable, asksOf, sectionsOf, section, reportCells, reportLinks, endsOn };
})();
