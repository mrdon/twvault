// Where the helper's layout and skin are kept (assist.js): on the
// player's account, so they follow the player to any computer, with a
// copy in this browser's localStorage for when the server can't be
// reached (and for choices made before accounts kept them).
//
// The play page puts the account's choice on the pickers' box
// (#helper-picks): data-layout ("" until one is saved) and data-skins
// (JSON, layout -> skin). On load the account's choice is copied over
// the browser's, so it wins; each change the player makes is written
// here and POSTed to data-prefs-url as JSON with data-csrf in the
// X-CSRF-Token header, as feedback.js posts (web/helper_prefs.go). An
// account with nothing saved yet learns this browser's choice, if it
// has one, the first time.
(function () {
	"use strict";

	const LAYOUTS = ["classic", "hud", "bridge", "off"];
	const SKINS = ["win95", "bbs", "lcars"];
	const KEY_LAYOUT = "twmp.helperLayout";
	const KEY_SKIN = "twmp.helperSkin."; // + layout: each keeps its own
	const KEY_OLD = "twmp.helperTheme"; // before layouts and skins
	const SAVE_DELAY = 300; // ms: a layout change also sets its skin; send once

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

	// skinsOf reads data-skins, keeping only names this page knows.
	function skinsOf(box) {
		let m = {};
		try { m = JSON.parse(box.dataset.skins || "{}") || {}; } catch { /* none */ }
		const out = {};
		for (const [layout, skin] of Object.entries(m)) {
			if (LAYOUTS.includes(layout) && SKINS.includes(skin)) out[layout] = skin;
		}
		return out;
	}

	class Prefs {
		// box is #helper-picks, or null (no account: the browser alone).
		constructor(box) {
			const d = (box && box.dataset) || {};
			this.url = d.prefsUrl || "";
			this.csrf = d.csrf || "";
			this.timer = null;
			migrate();
			const account = LAYOUTS.includes(d.layout) ? d.layout : "";
			// Only a browser that chose something before teaches the
			// account; a fresh one would push the defaults over nothing.
			this.teach = !account && load(KEY_LAYOUT) !== null;
			if (account) {
				save(KEY_LAYOUT, account);
				for (const [layout, skin] of Object.entries(skinsOf(box))) save(KEY_SKIN + layout, skin);
			}
		}

		layout() { return load(KEY_LAYOUT); }
		skin(layout) { return load(KEY_SKIN + layout); }
		setLayout(name) { save(KEY_LAYOUT, name); }
		setSkin(layout, name) { save(KEY_SKIN + layout, name); }

		// remember saves the layout in use and its skin ("" for none) to
		// the account, shortly, so a layout change and the skin it brings
		// make one request. A failure leaves the browser's copy.
		remember(layout, skin) {
			if (!this.url) return;
			clearTimeout(this.timer);
			this.timer = setTimeout(() => {
				fetch(this.url, {
					method: "POST",
					credentials: "same-origin",
					headers: { "Content-Type": "application/json", "X-CSRF-Token": this.csrf },
					body: JSON.stringify({ layout, skin: skin || "" }),
				}).then((r) => {
					if (!r.ok) console.warn("helper: saving layout and skin answered " + r.status);
				}).catch((err) => console.warn("helper: saving layout and skin failed", err));
			}, SAVE_DELAY);
		}
	}

	Prefs.LAYOUTS = LAYOUTS;
	Prefs.SKINS = SKINS;
	window.TwHelperPrefs = Prefs;
})();
