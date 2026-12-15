// The "hud" layout's question form (assist-hud.js ask keeps it across
// renders, so a View doesn't wipe the typing): a small dialog with a
// field per question (a list where it has choices), the default filled
// in; Run and Cancel. h is the controller (assist.js), it the item.
(function () {
	"use strict";
	const { el, asksOf, endsOn, choicesOf, longChoices, matching } = window.TwHelperKit;

	// fill puts a question's choices matching text in its select, keeping
	// the pick where it still matches. Where the core searches (Ask.search:
	// only the nearest of many listed) and nothing listed matches, the
	// typed text is the one option, for the core to find.
	function fill(sel, a, text) {
		const was = sel.value;
		sel.replaceChildren();
		const ms = matching(a, text);
		for (const x of ms) {
			const o = el("option", "", x.label);
			o.value = x.c;
			sel.append(o);
		}
		if (!ms.length && a.search && text) {
			const o = el("option", "", "Find \u201c" + text + "\u201d");
			o.value = text;
			sel.append(o);
		}
		if (ms.some((x) => x.c === was)) sel.value = was;
	}

	window.TwHudAsk = function (h, it) {
		const f = el("form", "hud-ask");
		f.append(el("div", "hud-asktitle", it.label));
		const fields = el("div", "hud-fields");
		const inputs = asksOf(it).map((a) => {
			let input;
			let find = null;
			if (choicesOf(a).length) {
				input = el("select");
				fill(input, a, "");
				if (a.default) input.value = a.default;
				if (longChoices(a)) {
					// Many (a player's planets): a box above narrows the list.
					find = el("input", "hud-find");
					find.type = "search";
					find.placeholder = "Find…";
					find.autocomplete = "off";
					find.addEventListener("input", () => fill(input, a, find.value.trim()));
				}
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
			label.append(el("span", "", a.prompt));
			if (find) label.append(find);
			label.append(input);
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
		const ok = el("button", "hud-btn hud-default", it.submit || (it.anytime ? "OK" : "Run"));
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
		return f;
	};
})();
