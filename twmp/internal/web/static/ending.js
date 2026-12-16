// A game's ending on its own page (games_ending.go): the member's
// ending played in the product terminal, framed as the play page frames
// it in the member's helper layout and skin (the HUD's window, or the
// plain screen), at 80x25 with no scrollback. Esc (or Skip) jumps to
// the final standings; any key or a click answers a prompt.
(function () {
	"use strict";

	const root = document.getElementById("ending");
	if (!root) return;
	const $ = (id) => document.getElementById(id);
	const els = { term: $("term"), area: $("ending-area"), status: $("ending-status"), skip: $("ending-skip"),
		again: $("ending-again") };
	const SKINS = ["win95", "bbs", "lcars"];

	// frame puts the HUD layout's window round the screen, as
	// assist-hud.js does, in the member's skin for it.
	function frame() {
		let layout = root.dataset.layout, skins = {};
		try { layout = layout || localStorage.getItem("twmp.helperLayout") || ""; } catch { /* private mode */ }
		try { skins = JSON.parse(root.dataset.skins || "{}") || {}; } catch { /* none */ }
		if (layout !== "hud") return;
		let skin = skins.hud;
		try { skin = skin || localStorage.getItem("twmp.helperSkin.hud"); } catch { /* private mode */ }
		if (!SKINS.includes(skin)) skin = SKINS[0];
		els.area.classList.add("withhud", "endinghud", "helper-hud", "skin-" + skin);
		const bar = document.createElement("div");
		bar.className = "hud-termbar title-bar lcars-bar horizontal";
		const title = document.createElement("span");
		title.className = "hud-termtitle title-bar-text lcars-title";
		title.textContent = "TradeWars 2002 – " + (root.dataset.game || "");
		bar.append(title);
		const foot = document.createElement("div");
		foot.className = "hud-termstatus status-bar lcars-bar horizontal";
		const hint = document.createElement("span");
		hint.className = "hud-tpane status-bar-field";
		hint.textContent = "Esc skips";
		foot.append(hint);
		els.term.before(bar);
		els.term.after(foot);
	}

	// fit picks the largest crisp font (steps of 8px) that fits the width.
	function fit(term) {
		const screen = els.term.querySelector(".xterm-screen");
		const cell = screen.offsetWidth / term.cols / term.options.fontSize;
		if (!cell) return;
		const cs = getComputedStyle(root);
		// A HUD window is as wide as what's in it, so the room is the
		// page's, less the window's frame.
		const box = els.area.classList.contains("withhud") ? els.area.clientWidth - 80
			: root.clientWidth - parseFloat(cs.paddingLeft) - parseFloat(cs.paddingRight);
		const tall = innerHeight - root.getBoundingClientRect().top - 60;
		const byH = tall / term.rows / (screen.offsetHeight / term.rows / term.options.fontSize);
		const size = Math.max(8, Math.min(32, Math.floor(Math.min(box / term.cols / Math.max(cell, 9 / 16), byH) / 8) * 8));
		if (size !== term.options.fontSize) term.options.fontSize = size;
	}

	async function main() {
		try { await document.fonts.load('16px "IBM VGA"'); } catch { /* fall back */ }
		frame();
		const term = new window.Terminal({
			cols: 80, rows: 25,
			fontFamily: '"IBM VGA", monospace', fontSize: 16, lineHeight: 1, letterSpacing: 0,
			theme: window.TwChunks.vga, cursorBlink: false, cursorStyle: "underline", disableStdin: true,
			scrollback: 0, drawBoldTextInBrightColors: true, customGlyphs: true,
		});
		term.loadAddon(new window.CanvasAddon.CanvasAddon());
		term.open(els.term);
		window.twTerm = term; // for debugging and tests
		fit(term);
		addEventListener("resize", () => fit(term));
		const player = window.TwChunks.Player(term);
		window.TwChunks.keys(player, root);
		player.onWait = (on) => { els.status.textContent = on ? "Press any key" : ""; };
		// The last prompt is "Press any key for the podium": answered, it
		// goes to the game page's podium (or its result, while the game
		// plays on and the podium waits).
		player.onEnd = () => {
			els.status.textContent = "The end";
			els.skip.hidden = true;
			els.again.hidden = false;
			if (root.dataset.after) location.assign(root.dataset.after);
		};
		els.skip.addEventListener("click", () => player.skip());
		els.again.addEventListener("click", () => {
			els.again.hidden = true;
			els.skip.hidden = false;
			player.play();
		});
		try {
			player.load(await window.TwChunks.fetchMovie(root.dataset.src));
		} catch (e) {
			els.status.textContent = String(e.message || e);
			return;
		}
		window.twEnding = player; // for tests and screenshots
		player.play();
	}
	main();
})();
