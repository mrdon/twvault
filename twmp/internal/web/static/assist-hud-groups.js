// The helper's actions by kind (View.groups: Trade, Move, Fight,
// Planets...; each item names its own, item.group). A busy spot offered
// a dozen actions at once, so a layout shows the kinds with a likely
// item (what follows from where the ship is) open and folds the others
// to a header with a count. The HUD's actions bar (assist-hud.js) and
// the classic bar (assist-classic.js) both use this.
//
// What the player opens or folds is kept for the session, per kind
// (sessionStorage): it is how this tab shows the bar, not a game
// setting. A kind the player never touched follows the View.
(function () {
	"use strict";
	const { el, sectionsOf } = window.TwHelperKit;
	const KEY = "twmp.helperOpen"; // {kind: true|false}, the player's own choices

	function load() {
		try {
			const m = JSON.parse(sessionStorage.getItem(KEY) || "{}");
			return m && typeof m === "object" && !Array.isArray(m) ? m : {};
		} catch { return {}; } // private mode, or a value we didn't write
	}

	// Reports and settings have menus of their own: not actions.
	const NOT_ACTIONS = new Set(["reports", "settings"]);

	// kinds lists the View's action kinds, each with its items once (an
	// item can be in "here" and in its list; the first is kept) and the
	// section each came from: [{id, title, likely, items: [{it, from}]}].
	// A View without groups (an older core) gets one kind per section,
	// all open.
	function kinds(v) {
		const secs = sectionsOf(v).filter((s) => !NOT_ACTIONS.has(s.id));
		const seen = new Set();
		const rows = [];
		for (const s of secs) {
			for (const it of s.items || []) {
				if (seen.has(it.id)) continue;
				seen.add(it.id);
				rows.push({ it, from: s.id || "" });
			}
		}
		const gs = v && Array.isArray(v.groups) && v.groups.length ? v.groups :
			secs.map((s) => ({ id: s.id || s.title, title: s.title, likely: true, section: true }));
		return gs.map((g) => ({
			id: g.id, title: g.title, likely: !!g.likely,
			items: rows.filter((r) => (g.section ? (r.from || r.it.group) === g.id : r.it.group === g.id)),
		})).filter((g) => g.items.length);
	}

	class Groups {
		constructor(onChange) {
			this.chosen = load();
			this.onChange = onChange;
		}

		// isOpen: the player's choice for this kind, else open when it
		// holds a likely item, or when no kind does (nothing to put first).
		isOpen(g, all) {
			const c = this.chosen[g.id];
			if (typeof c === "boolean") return c;
			return g.likely || !all.some((x) => x.likely);
		}

		toggle(id, open) {
			this.chosen[id] = !open;
			try { sessionStorage.setItem(KEY, JSON.stringify(this.chosen)); } catch { /* private mode */ }
			this.onChange(id);
		}

		// head is a kind's legend: the whole of it is one button with a
		// ▾/▸ marker and how many items it holds, so a click anywhere on
		// it or Enter/Space opens or folds it. pinned: shown open whatever
		// the player chose (a question is being asked in it), so the
		// button says so rather than appear to do nothing.
		head(id, title, open, pinned, count) {
			const legend = el("legend", "hud-ghead");
			const b = el("button", "hud-gtoggle");
			b.type = "button";
			b.setAttribute("aria-expanded", String(open));
			b.append(el("span", "hud-gmark", open ? "▾" : "▸"), el("span", "hud-gtitle", title));
			if (!open && count) b.append(el("span", "hud-gcount", String(count)));
			b.title = pinned ? "Open while you answer its questions" : (open ? "Fold " : "Open ") + title;
			b.disabled = pinned;
			b.addEventListener("click", () => this.toggle(id, open));
			legend.append(b);
			return legend;
		}

		// summary is what a folded kind still says when it holds a likely
		// item the player folded away: that item, and how many more.
		summary(items) {
			const it = items[0];
			const line = el("div", "hud-gsummary");
			if (it.key) line.append(el("span", "hud-key", it.key));
			line.append(el("span", "hud-glabel", it.label + (it.detail ? " · " + it.detail : "")));
			if (items.length > 1) line.append(el("span", "hud-gmore", "+" + (items.length - 1)));
			return line;
		}
	}

	Groups.kinds = kinds;
	window.TwHelperGroups = Groups;
	window.TwHudGroups = Groups;
})();
