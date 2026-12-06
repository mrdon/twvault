// The "minimal" layout for the built-in helper (assist.js is the
// controller). A strip of buttons under the terminal holding only what
// follows from where the ship is (the View's "here" section), and a Stop
// button while an errand runs. No status line, no Note, no lists, no
// hotkeys: the keyboard stays the game's. Every question takes its
// default (the core's defaults are the player's remembered answers), so
// a click runs at once; a question with no default is asked inline in
// the strip. The look comes from the skin class and its --hs-* variables
// (assist-minimal.css).
(function () {
	"use strict";
	const { el, asksOf, section } = window.TwHelperKit;

	// How long a failure note stays in the strip.
	const FLASH_MS = 6000;

	function hereItems(v) {
		const s = section(v, "here");
		return s && Array.isArray(s.items) ? s.items : [];
	}

	class MinimalLayout {
		// bbs first: minimal's default skin (helper-features.md).
		static skins = ["bbs", "windows"];
		static statusLine = false;

		constructor(h, { crt }) {
			this.h = h;
			this.crt = crt;
			this.root = el("div", "assist-min");
			this.root.setAttribute("role", "toolbar");
			this.root.setAttribute("aria-label", "Helper");
			this.root.hidden = true;
			crt.after(this.root);
		}
		mount() {
			// A note from before the switch is old news: don't flash it.
			this.lastNote = (this.h.view && this.h.view.note) || "";
			this.root.hidden = false;
		}
		unmount() { this.dismiss(); this.root.hidden = true; }
		roots() { return [this.root]; }
		focusAsk() { const i = this.root.querySelector("input, select"); if (i) i.focus(); }

		// render keeps the elements of buttons that stay (the same item,
		// or Stop) and only updates them: views arrive several times a
		// second during an errand, and a button replaced between press
		// and release never gets its click.
		render() {
			const h = this.h, v = h.view;
			const old = this.kept || new Map();
			const kept = new Map();
			const take = (key, make) => {
				const e = old.get(key) || make();
				kept.set(key, e);
				return e;
			};
			this.noteSeen(v);
			const out = [];
			if (v && v.running) {
				const stop = take("stop", () => {
					const b = this.button("", () => h.stop());
					b.classList.add("mn-stop");
					return b;
				});
				stop.textContent = v.running.stopping ? "Stopping…" : "Stop (Esc)";
				stop.disabled = !!v.running.stopping;
				stop.title = v.running.label;
				out.push(stop);
			} else if (v && v.ready) {
				const asking = h.asking && h.asking.item.id;
				for (const it of hereItems(v)) {
					if (it.id === asking) {
						out.push(take("ask:" + it.id, () => this.ask(it)));
						continue;
					}
					const b = take("item:" + it.id, () => this.button("", () => this.choose(b.item)));
					b.item = it;
					b.textContent = it.label;
					b.title = it.detail || "";
					out.push(b);
				}
			}
			if (this.flash) out.push(this.flash);
			this.kept = kept;
			this.root.replaceChildren(...out);
		}

		// noteSeen flashes a new failure note (note_kind "failed"; done and
		// stopped endings stay silent): without a status line a refused
		// errand would look like a click that did nothing. The
		// core clears the note when the next item runs, so the same words
		// failing twice flash twice.
		noteSeen(v) {
			const note = v && !v.running ? v.note || "" : "";
			if (v && v.running) this.dismiss();
			if (note === (this.lastNote || "")) return;
			this.lastNote = note;
			if (note && v.note_kind === "failed") this.showFlash(note);
		}

		showFlash(text) {
			this.dismiss();
			const f = el("span", "mn-note");
			f.setAttribute("role", "alert");
			f.append(el("span", "mn-notetext", text));
			const x = this.button("×", () => { this.dismiss(); this.render(); this.h.focusTerm(); });
			x.classList.add("mn-dismiss");
			x.title = "Dismiss";
			x.setAttribute("aria-label", "Dismiss");
			f.append(x);
			this.flash = f;
			this.flashTimer = setTimeout(() => { this.dismiss(); this.render(); }, FLASH_MS);
		}

		dismiss() {
			clearTimeout(this.flashTimer);
			this.flash = null;
		}

		button(text, onClick) {
			const b = el("button", "mn-btn", text);
			b.type = "button";
			b.addEventListener("click", onClick);
			return b;
		}

		// choose runs the item with every default; only a question the
		// core left without one is put to the player.
		choose(it) {
			const asks = asksOf(it);
			if (asks.every((a) => a.default !== undefined && a.default !== "")) {
				this.h.runDefaults(it);
				return;
			}
			this.h.choose(it);
		}

		// ask is the inline form for an item's questions: a field per
		// question, a select where the answer must be one of its choices.
		ask(it) {
			const h = this.h;
			const f = el("form", "mn-ask");
			f.append(el("span", "mn-asklabel", it.label));
			const fields = asksOf(it).map((a) => {
				let input;
				if (a.choices && a.choices.length) {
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
					input.size = 6;
					input.placeholder = a.default || "";
				}
				const label = el("label", "", a.prompt + " ");
				label.append(input);
				f.append(label);
				return { a, input };
			});
			const ok = el("button", "mn-btn", "Run");
			ok.type = "submit";
			const cancel = this.button("Cancel", () => h.cancel());
			f.append(ok, cancel);
			f.addEventListener("submit", (e) => {
				e.preventDefault();
				h.run(it, fields.map(({ a, input }) => input.value));
			});
			f.addEventListener("keydown", (e) => { if (e.key === "Escape") h.cancel(); });
			return f;
		}
	}

	(window.TwHelperLayouts ||= {}).minimal = MinimalLayout;
})();
