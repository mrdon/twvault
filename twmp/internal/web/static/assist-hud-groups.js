// The "hud" layout's actions bar groups (assist-hud.js draws them):
// each can fold to its header line, so a player with many actions
// starred keeps the bar short. Folding is how this browser shows the
// bar, not a game setting, so it lives in localStorage, as the
// layout's copy does (assist-prefs.js), not on the account.
(function () {
	"use strict";
	const { el } = window.TwHelperKit;
	const KEY = "twmp.helperFolded"; // a JSON list of folded section ids

	function load() {
		try {
			const ids = JSON.parse(localStorage.getItem(KEY) || "[]");
			return new Set(Array.isArray(ids) ? ids.map(String) : []);
		} catch { return new Set(); } // private mode, or a value we didn't write
	}

	class HudGroups {
		constructor(onChange) {
			this.folded = load(); // everything starts unfolded
			this.onChange = onChange;
		}

		isFolded(id) { return this.folded.has(id); }

		toggle(id) {
			if (this.folded.has(id)) this.folded.delete(id); else this.folded.add(id);
			try { localStorage.setItem(KEY, JSON.stringify([...this.folded])); } catch { /* private mode */ }
			this.onChange(id);
		}

		// head is a group's legend: the whole of it is one button with a
		// ▾/▸ marker, so a click anywhere on it or Enter/Space folds it.
		// open says whether it shows its rows now; pinned: it is shown
		// open whatever the player chose (a question is being asked in it),
		// so the button says so rather than appear to do nothing.
		head(id, title, open, pinned) {
			const legend = el("legend", "hud-ghead");
			const b = el("button", "hud-gtoggle");
			b.type = "button";
			b.setAttribute("aria-expanded", String(open));
			b.append(el("span", "hud-gmark", open ? "▾" : "▸"), el("span", "hud-gtitle", title));
			b.title = pinned ? "Open while you answer its questions" : (open ? "Fold " : "Unfold ") + title;
			b.disabled = pinned;
			b.addEventListener("click", () => this.toggle(id));
			legend.append(b);
			return legend;
		}

		// summary is what a folded group still says: its first item (in
		// "here" what follows from the place, the pair under way first),
		// and how many more there are.
		summary(items) {
			const it = items[0];
			const line = el("div", "hud-gsummary");
			if (it.key) line.append(el("span", "hud-key", it.key));
			line.append(el("span", "hud-glabel", it.label + (it.detail ? " · " + it.detail : "")));
			if (items.length > 1) line.append(el("span", "hud-gmore", "+" + (items.length - 1)));
			return line;
		}
	}

	window.TwHudGroups = HudGroups;
})();
