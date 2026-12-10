// What the "hud" layout's files share (assist-hud.js, the layout;
// assist-hud-menu.js, its menu bar): pure helpers that read a View.
(function () {
	"use strict";
	const ESC = "\x1b";
	const SEGMENTS = 20; // blocks in the progress bar

	// Sections before the core gave them ids are known by their titles.
	const TITLE_IDS = { "From here": "here", "Port pairs you know": "pairs", "Commands": "commands" };
	function sectionID(s) { return s.id || TITLE_IDS[s.title] || ""; }

	// The menu bar's Reports and Settings take these sections, by id, so
	// whatever the core adds to them shows there. Every other section,
	// one the page doesn't know included, holds actions: too many to list
	// flatly, so the actions bar and the top of the Game menu show the
	// starred and pinned ones (View items' starred, pinned), and the Game
	// menu has all of them a step away, a submenu per section.
	const MENU_OF = { reports: "reports", settings: "settings" };
	function menuOf(s) { return MENU_OF[sectionID(s)] || ""; }
	function isAction(s) { return !menuOf(s); }

	// onBar: an action item the actions bar shows.
	function onBar(it) { return !!(it.starred || it.pinned); }

	// starLabel is a star toggle's words, for its title and screen readers.
	function starLabel(it) {
		return (it.starred ? "Unstar " : "Star ") + it.label + (it.starred ? "" : ": show it on the bar");
	}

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

	// refit has play.js fit the terminal to its room now (on resize; the
	// area's --term-* variables, assist-hud.css, say how).
	function refit() { requestAnimationFrame(() => window.dispatchEvent(new Event("resize"))); }

	window.TwHud = { ESC, SEGMENTS, sectionID, menuOf, isAction, onBar, starLabel, num, SIDE, progressOf, message, settings, refit };
})();
