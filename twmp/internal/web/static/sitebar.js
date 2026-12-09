// The site's top bar on the Play page: folded away by default, so the
// terminal gets its height, and brought back by the tab hanging from the
// top edge (sitebar.css; each skin draws its own) or Ctrl+Alt+M. The
// choice is the browser's (localStorage), like the helper's layout.
//
// The key: Ctrl+letter is a control code the game reads, Alt+letter is
// the HUD's (and Alt alone, F10 its menu bar), Shift+Page the scrollback.
// Ctrl+Alt+M reaches none of them: a door has no use for ESC + CR. It is
// matched by physical key and never with AltGr, so typing a character
// such as AltGr+M still works.
(function () {
	"use strict";

	const tab = document.getElementById("sitebar-tab");
	const bar = document.getElementById("topbar");
	if (!tab || !bar) return;

	const KEY = "twmp.siteBar";
	const html = document.documentElement;

	function load() {
		try { return localStorage.getItem(KEY) === "shown"; } catch { return false; }
	}
	function save(shown) {
		try {
			if (shown) localStorage.setItem(KEY, "shown");
			else localStorage.removeItem(KEY);
		} catch { /* private mode */ }
	}

	function set(shown, remember) {
		// Focus in a bar that goes away would be lost: keep it on the tab.
		if (!shown && bar.contains(document.activeElement)) tab.focus();
		html.classList.toggle("sitebar-open", shown);
		tab.setAttribute("aria-expanded", String(shown));
		if (remember) save(shown);
		// The terminal fits the room it has (play.js, on resize).
		requestAnimationFrame(() => window.dispatchEvent(new Event("resize")));
	}

	function toggle() { set(!html.classList.contains("sitebar-open"), true); }

	tab.addEventListener("click", (e) => {
		toggle();
		// A click (not Enter or Space on the tab) goes back to typing.
		if (e.detail > 0) {
			const t = document.querySelector("#term textarea");
			if (t) t.focus();
		}
	});

	// Capture, before xterm.js turns it into keys for the game.
	document.addEventListener("keydown", (e) => {
		if (e.code !== "KeyM" || !e.ctrlKey || !e.altKey || e.metaKey) return;
		if (e.getModifierState && e.getModifierState("AltGraph")) return;
		e.preventDefault();
		e.stopPropagation();
		if (!e.repeat) toggle();
	}, true);

	if (load()) set(true, false);
})();
