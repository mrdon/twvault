// The hud layout's log (assist-hud.js), under the terminal, in two
// tabs. Messages: what mattered, a line each, so it stays readable
// after the next thing happens: actions' and scripts' results (not a
// plain arrival), the game's mail, what happened to the player, and who
// else is in their sector. Events: every game event the page is
// sent (kept as window.twEvents: assist-hud-events.js), a line each
// (assist-hud-events.js). The view carries only the latest note, so
// lines are kept here, for this page only; a running errand's progress
// is Messages' live last line. A tab not shown counts its new lines.
(function () {
	"use strict";
	const { el } = window.TwHelperKit;
	const KEEP = 200; // lines kept a tab; older ones drop off the top

	class HudLog {
		constructor() {
			this.node = el("section", "assist-hud hud-reportbox hud-logbox");
			this.node.setAttribute("aria-label", "Log");
			const head = el("div", "hud-rtitle hud-logtabs");
			head.setAttribute("role", "tablist");
			this.tabs = {};
			for (const [id, label] of [["msgs", "Messages"], ["events", "Events"]]) {
				const b = el("button", "hud-btn hud-logtab");
				b.type = "button";
				b.setAttribute("role", "tab");
				b.addEventListener("click", () => this.show(id));
				head.append(b);
				const body = el("div", "hud-rbody hud-log");
				body.setAttribute("role", "log");
				body.hidden = true;
				this.tabs[id] = { label, button: b, body, lines: [], unread: 0 };
			}
			this.node.append(head, this.tabs.msgs.body, this.tabs.events.body);
			this.current = "msgs";
			this.lastNote = null;
			this.lastRun = null;
			this.text = new window.TwEventText();
			this.view = null;
			this.message = null;
			for (const e of window.twEvents || []) this.event(e, true);
			addEventListener("tw-event", (ev) => this.event(ev.detail));
			this.show("msgs");
		}

		show(id) {
			this.current = id;
			for (const [k, t] of Object.entries(this.tabs)) {
				const on = k === id;
				t.body.hidden = !on;
				t.button.classList.toggle("on", on);
				t.button.setAttribute("aria-selected", on ? "true" : "false");
				if (on) t.unread = 0;
				t.button.textContent = t.label + (t.unread ? " (" + t.unread + ")" : "");
			}
			this.draw("msgs");
			this.draw("events");
			// Drawn while hidden it could not tell its foot: show the latest.
			const b = this.tabs[id].body;
			b.scrollTop = b.scrollHeight;
		}

		// render takes the new view's note and errand into Messages.
		render(v, message) {
			this.view = v;
			this.message = message;
			if (v && !v.offline) this.take(v);
			this.draw("msgs");
		}

		take(v) {
			// A run's progress is the live last line; its result is logged
			// as it ends, even when it reads as the last one did, and
			// otherwise a note only when it changes. A plain arrival is
			// left out (note_routine): the Events tab has the sector.
			const run = v.running ? v.running.label : null;
			const ended = this.lastRun && !run;
			if (v.note && !run && !v.note_routine && (ended || v.note !== this.lastNote)) {
				const warn = v.note_kind === "failed" || v.note_kind === "stopped";
				this.add("msgs", v.note, warn ? "warn" : "");
			}
			this.lastRun = run;
			this.lastNote = v.note || null;
		}

		// event takes a game event into Events, and Messages when it
		// matters to the player.
		event(e, quiet) {
			const ls = this.text.lines(e);
			for (const l of ls) {
				this.add("events", l.text, l.important ? "hot" : "");
				if (l.important) this.add("msgs", l.text, "hot");
			}
			if (ls.length && !quiet) { this.draw("events"); this.draw("msgs"); }
		}

		add(id, text, kind = "") {
			const t = this.tabs[id];
			t.lines.push({ text, kind });
			if (t.lines.length > KEEP) t.lines.splice(0, t.lines.length - KEEP);
			if (id !== this.current) {
				t.unread++;
				t.button.textContent = t.label + " (" + t.unread + ")";
			}
		}

		// draw shows a tab's lines, keeping the scroll at the foot if it
		// was there.
		draw(id) {
			const t = this.tabs[id], b = t.body, v = this.view;
			const atFoot = b.scrollHeight - b.scrollTop - b.clientHeight < 4;
			const rows = t.lines.map((l) => el("div", "hud-rline" + (l.kind ? " " + l.kind : ""), l.text));
			if (id === "msgs" && this.message) {
				if (v && v.running && !v.offline) rows.push(el("div", "hud-rline busy", this.message(v)));
				else if (!t.lines.length) rows.push(el("div", "hud-rline dim", this.message(v)));
			}
			b.replaceChildren(...rows);
			if (atFoot) b.scrollTop = b.scrollHeight;
		}
	}

	window.TwHudLog = HudLog;
})();
