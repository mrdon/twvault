// Page side of tw in the browser: the version and helper pickers, the
// xterm.js screen and the controls. The emulator itself runs in worker.js;
// the field guide beside the screen is guide.js.
"use strict";

(() => {
	// Content-hashed asset URLs, filled in by cmd/twweb.
	const assets = (() => {
		try { return JSON.parse(document.querySelector('meta[name="tw-assets"]').content); } catch { return {}; }
	})();
	const url = (p) => assets[p] || "/" + p;
	const params = new URLSearchParams(location.search);
	const debug = params.has("debug");
	// TW registration codes from twweb's environment, by variable name.
	const regKeys = () => {
		try { return JSON.parse(document.querySelector('meta[name="tw-reg-keys"]').content); } catch { return {}; }
	};

	const $ = (id) => document.getElementById(id);
	const els = { version: $("version"), name: $("name"), play: $("play"), hangup: $("hangup"), nextday: $("nextday"), reset: $("reset"), status: $("status"),
		helper: $("helper"), helperBox: $("helper-box"), mods: $("mods"), modsBox: $("mods-box"), screen: $("screen"), keybar: $("keybar") };

	// Per-viewer conveniences only; the page works without storage.
	const store = {
		get(k) { try { return localStorage.getItem("tw." + k); } catch { return null; } },
		set(k, v) { try { localStorage.setItem("tw." + k, v); } catch { /* ignore */ } },
	};

	// The standard VGA text-mode palette.
	const vga = {
		black: "#000000", red: "#aa0000", green: "#00aa00", yellow: "#aa5500",
		blue: "#0000aa", magenta: "#aa00aa", cyan: "#00aaaa", white: "#aaaaaa",
		brightBlack: "#555555", brightRed: "#ff5555", brightGreen: "#55ff55", brightYellow: "#ffff55",
		brightBlue: "#5555ff", brightMagenta: "#ff55ff", brightCyan: "#55ffff", brightWhite: "#ffffff",
		background: "#000000", foreground: "#aaaaaa", cursor: "#aaaaaa", cursorAccent: "#000000",
		selectionBackground: "#00aaaa80",
	};

	let term, worker, selected = null, playing = false;
	// The next day: wanted (hanging up first), then under way until the
	// game starts again.
	let dayWanted = false, dayRunning = false;
	const byId = {}; // version id -> {id, title, game, year, author, helpers}

	function setStatus(text, err) {
		els.status.textContent = text || "";
		els.status.classList.toggle("err", !!err);
	}

	function setPlaying(on) {
		playing = on;
		els.play.disabled = on || !selected;
		els.reset.disabled = on || !selected;
		els.hangup.disabled = !on;
		setNextDay();
		els.name.disabled = on;
		els.helper.disabled = on;
		els.mods.disabled = on;
		els.version.disabled = on;
	}

	// The picker: versions grouped under their game, as cmd/tw's menu.
	// ?v= and ?h= (links from the version and helper pages) win over the
	// last choice.
	function renderVersions(versions) {
		els.version.textContent = "";
		let group = null;
		for (const v of versions) {
			byId[v.id] = v;
			if (!group || group.label !== v.game) {
				group = document.createElement("optgroup");
				group.label = v.game;
				els.version.append(group);
			}
			const o = document.createElement("option");
			o.value = v.id;
			o.textContent = v.year ? `${v.title} (${v.year})` : v.title;
			group.append(o);
		}
		els.version.disabled = false;
		const want = [params.get("v"), store.get("version"), "1.03d"].find((id) => id && byId[id]);
		select(want || versions[0].id, params.get("h"));
	}

	function setNextDay() {
		els.nextday.disabled = !selected || !(byId[selected] && byId[selected].nextDay) || dayWanted || dayRunning;
	}

	function select(id, helper) {
		selected = id;
		els.version.value = id;
		els.play.disabled = playing || !id;
		els.reset.disabled = playing || !id;
		setNextDay();
		renderHelpers(id, helper);
		renderMods(id);
		changed();
	}

	// Helpers: period terminal programs a player ran between them and
	// the modem (TWHELP...), offered for the versions they work with.
	function renderHelpers(id, want) {
		const hs = (byId[id] && byId[id].helpers) || [];
		if (want == null) want = els.helper.value || store.get("helper") || "";
		els.helper.textContent = "";
		const none = document.createElement("option");
		none.value = "";
		none.textContent = "None";
		els.helper.append(none);
		for (const h of hs) {
			const o = document.createElement("option");
			o.value = h.id;
			o.textContent = `${h.name} (${h.year})`;
			els.helper.append(o);
		}
		els.helper.value = hs.some((h) => h.id === want) ? want : "";
		els.helperBox.hidden = hs.length === 0;
	}

	// Mods: period sysop add-ons (a roaming StarDock, bank interest...)
	// that change the game's universe each night. Ones that conflict
	// (rewrite the same records) can't be picked together: the engine
	// refuses the pair.
	function renderMods(id) {
		const ms = (byId[id] && byId[id].mods) || [];
		const want = (store.get("mods." + id) || "").split(",");
		els.mods.textContent = "";
		for (const m of ms) {
			const o = document.createElement("option");
			o.value = m.id;
			o.textContent = `${m.name} (${m.year})${m.destructive ? " - destructive" : ""}`;
			o.title = `${m.desc} By ${m.author}; runs ${m.hooks}.${m.conflicts ? " Not with: " + m.conflicts + "." : ""}`;
			o.selected = want.includes(m.id);
			els.mods.append(o);
		}
		els.mods.size = Math.min(6, Math.max(2, ms.length));
		els.modsBox.hidden = ms.length === 0;
	}

	const currentMods = () => els.modsBox.hidden ? [] : [...els.mods.selectedOptions].map((o) => o.value);

	const currentHelper = () => els.helperBox.hidden ? "" : els.helper.value;

	// changed keeps the URL (shareable, and what a reload restores) and
	// the field guide in step with the pickers.
	function changed() {
		const q = new URLSearchParams(location.search);
		q.set("v", selected);
		if (currentHelper()) q.set("h", currentHelper()); else q.delete("h");
		history.replaceState(null, "", "?" + q.toString().replace(/%2F/g, "/"));
		window.twGuide.update(byId[selected], currentHelper());
	}

	// play starts the selected game. A version's first game normally
	// starts from a pre-made universe (made by its setup program when the
	// site was built); newUniverse runs that setup here instead, showing
	// its screen, and replaces this tab's game of that version. nextDay
	// moves the game on a day first, running its nightly maintenance.
	function play(newUniverse, nextDay) {
		if (playing || !selected) return;
		const name = els.name.value.trim() || "Player";
		store.set("version", selected);
		store.set("name", name);
		const helper = currentHelper();
		store.set("helper", helper);
		const mods = currentMods();
		store.set("mods." + selected, mods.join(","));
		term.reset();
		dayRunning = !!nextDay;
		setPlaying(true);
		setStatus(nextDay ? "Moving on to the next day…" : "Starting…");
		worker.postMessage({ type: "start", id: selected, name, newUniverse: !!newUniverse, nextDay: !!nextDay, helper, mods });
		term.focus();
	}

	function newUniverse() {
		if (playing || !selected) return;
		if (!confirm("Create a brand-new universe for this version with its own setup program? This tab's current game of it is lost.")) return;
		play(true);
	}

	// The next day, as a twvault player has it: hang up, let the game's
	// nightly maintenance (and the sysop's add-ons) run on the next day's
	// date, and call back to fresh turns. The game itself is the one to
	// hand out turns, when it sees the date has changed.
	function nextDay() {
		if (!selected || !byId[selected].nextDay || dayWanted || dayRunning) return;
		if (!playing) {
			play(false, true);
			return;
		}
		dayWanted = true;
		setNextDay();
		hangUp();
	}

	function hangUp() {
		if (!playing) return;
		setStatus("Hanging up…");
		term.write("\x1b[0m\r\n\x1b[90m[hanging up]\x1b[0m\r\n");
		worker.postMessage({ type: "hangup" });
	}

	// What xterm.js sends is what an ANSI terminal sent a BBS over the
	// modem: ESC [ A for the arrows, ESC O P for F1, CR for Enter, DEL for
	// Backspace (the engine turns that into DOS backspace, as cmd/tw does).
	// Characters outside ASCII have no CP437 meaning to a door, so they are
	// dropped.
	function sendKeys(data) {
		if (!playing) return;
		const bytes = [];
		for (const ch of data) {
			const c = ch.codePointAt(0);
			if (c < 0x80) bytes.push(c);
		}
		if (bytes.length) worker.postMessage({ type: "input", data: new Uint8Array(bytes) });
	}

	// With an input method active (IBus/Fcitx on Linux, notably in Firefox,
	// and the on-screen keyboards of Android phones) every keydown arrives
	// as key "Process"/"Unidentified" (keyCode 229) and the character only
	// in a later "input" event. xterm.js treats those as IME composition and
	// diffs its hidden textarea afterwards, which drops keys typed in quick
	// succession. Outside a real composition, take the character from the
	// input event ourselves and have xterm.js ignore the keydown. Phone
	// keyboards report Enter and Backspace the same way, as line-break and
	// delete input events.
	function fixProcessKeys(term) {
		let composing = false, pending = false;
		const ta = term.textarea;
		ta.addEventListener("compositionstart", () => { composing = true; });
		ta.addEventListener("compositionend", () => { composing = false; });
		term.attachCustomKeyEventHandler((e) => {
			if (e.type !== "keydown" || composing || e.isComposing) return true;
			if (e.key === "Process" || e.keyCode === 229) {
				pending = true;
				return false;
			}
			return true;
		});
		ta.addEventListener("input", (e) => {
			if (!pending || composing || e.isComposing) return;
			pending = false;
			// term.input raises onData like a typed key, so it reaches sendKeys.
			if (e.inputType === "insertText" && e.data) term.input(e.data, true);
			else if (e.inputType === "insertLineBreak" || e.inputType === "insertParagraph") term.input("\r", true);
			else if (e.inputType === "deleteContentBackward") term.input("\x7f", true);
			ta.value = "";
		});
	}

	// fit scales the terminal's font so its 80 columns fit the screen's
	// width (a phone), never above the VGA font's native 16px.
	function fit() {
		const box = els.screen.parentElement.clientWidth;
		const pad = els.screen.offsetWidth - els.screen.clientWidth + 2 * parseFloat(getComputedStyle(els.screen).paddingLeft);
		const cell = term.element.querySelector(".xterm-screen").offsetWidth / term.cols / term.options.fontSize;
		if (!cell) return;
		const size = Math.max(4, Math.min(16, Math.floor(((box - pad) / term.cols / cell) * 4) / 4));
		if (size !== term.options.fontSize) term.options.fontSize = size;
	}

	function onWorker(e) {
		const m = e.data;
		switch (m.type) {
		case "ready":
			renderVersions(m.versions);
			setStatus("");
			term.write("\x1b[90mPick a game and press Play.\x1b[0m\r\n");
			break;
		case "output":
			term.write(m.data);
			break;
		case "status":
			// First-run setup (e.g. TW2002's BIGBANG) is CPU-bound and runs
			// several times slower as WebAssembly than natively; its own
			// screen shows on the terminal while it works.
			setStatus(/first run/i.test(m.text) ? m.text + " This can take a few minutes in a browser." : m.text);
			if (!m.text && dayRunning) { // the game is starting: the day is done
				dayRunning = false;
				setNextDay();
			}
			if (m.text) term.write("\x1b[90m" + m.text + "\x1b[0m\r\n");
			break;
		case "exit": {
			const again = dayWanted && !m.error;
			dayWanted = dayRunning = false;
			setPlaying(false);
			term.write("\x1b[0m\r\n\x1b[90m[carrier lost]\x1b[0m\r\n");
			setStatus(m.error ? "The game stopped: " + m.error : "Disconnected.", !!m.error);
			if (again) play(false, true);
			break;
		}
		case "fatal":
			setPlaying(false);
			els.play.disabled = true;
			setStatus("The emulator failed to start: " + m.error, true);
			console.error(m.error);
			break;
		}
	}

	async function main() {
		els.name.value = store.get("name") || "Player";
		try { await document.fonts.load('16px "IBM VGA"'); } catch { /* fall back */ }
		// customGlyphs: xterm draws box-drawing, block and shade characters
		// itself, filling each cell exactly. The VGA font's own glyphs leave
		// seams between cells when scaled by 1.5 (24px cells are 13.5px wide).
		term = new Terminal({
			cols: 80, rows: 25,
			fontFamily: '"IBM VGA", monospace', fontSize: 16, lineHeight: 1, letterSpacing: 0,
			theme: vga, cursorBlink: true, cursorStyle: "underline",
			scrollback: 2000, drawBoldTextInBrightColors: true, customGlyphs: true,
		});
		term.open($("term"));
		term.onData(sendKeys);
		fixProcessKeys(term);
		window.twTerm = term; // for debugging, tests and the field guide
		fit();
		addEventListener("resize", fit);

		// A tap anywhere on the screen's frame focuses xterm.js's hidden
		// textarea, which is what opens a phone's on-screen keyboard.
		els.screen.addEventListener("click", () => term.focus());
		// Keys a phone keyboard lacks; mousedown is cancelled so the
		// terminal keeps focus (and the keyboard stays up).
		els.keybar.addEventListener("mousedown", (e) => e.preventDefault());
		els.keybar.addEventListener("click", (e) => {
			const b = e.target.closest("button[data-key]");
			if (b) { term.input(b.dataset.key, true); term.focus(); }
		});

		els.version.addEventListener("change", () => select(els.version.value));
		els.helper.addEventListener("change", changed);
		els.play.addEventListener("click", () => play());
		els.reset.addEventListener("click", newUniverse);
		els.hangup.addEventListener("click", hangUp);
		els.nextday.addEventListener("click", nextDay);
		els.name.addEventListener("keydown", (e) => { if (e.key === "Enter") play(); });
		// Leaving mid-game drops the game without its own clean exit.
		addEventListener("beforeunload", (e) => { if (playing) e.preventDefault(); });

		worker = new Worker(url("worker.js"));
		worker.onmessage = onWorker;
		worker.onerror = (e) => setStatus("The emulator failed: " + e.message, true);
		worker.postMessage({ type: "init", assets: {
			"tw.wasm": url("tw.wasm"), "wasm_exec.js": url("wasm_exec.js"),
			"memfs.js": url("memfs.js"), "fsbackend.js": url("fsbackend.js"),
		}, debug, regKeys: regKeys() });
	}

	main();
})();
