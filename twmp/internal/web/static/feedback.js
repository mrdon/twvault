// The feedback box, in a dialog the play page's Feedback button opens
// (and under the game's page), shown to signed-in players (the server decides who, and how
// many a day: web/feedback.go); "What's included" lists what it sends. Send (or Ctrl+Enter) POSTs the words and a
// snapshot of the page as JSON to the box's data-url, with the form's
// CSRF token; the server adds what it knows (the live call's recent
// events, if there is a call) and saves it for an agent to read later
// (docs/helper.md, "Feedback for agents"). It answers {"id"} or
// {"error"}. It needs no call: it works before dialling, after hanging
// up or being taken over, and with the socket dropped.
//
// Keys typed here are the box's: it sits outside the terminal, so none
// reach the game or the helper's hotkeys.
(function () {
	"use strict";

	const MAX_PICTURE = 700000; // a data URL longer than this is left out
	const TRANSCRIPT = 32 << 10; // the last output kept, ANSI and all

	// picture is the terminal as a PNG data URL: its canvas layers drawn
	// onto one. "" when it can't be had or is too big.
	function picture(screen) {
		try {
			const layers = screen.querySelectorAll("canvas");
			if (!layers.length) return "";
			const c = document.createElement("canvas");
			c.width = layers[0].width;
			c.height = layers[0].height;
			const g = c.getContext("2d");
			g.fillStyle = "#000";
			g.fillRect(0, 0, c.width, c.height);
			for (const l of layers) g.drawImage(l, 0, 0);
			const url = c.toDataURL("image/png");
			return url.length <= MAX_PICTURE ? url : "";
		} catch {
			return "";
		}
	}

	// Feedback wires the box. term is the xterm.js terminal and screen
	// its element (both absent off the play page); helper() is the
	// built-in helper's front end or null; connected() says whether the
	// call is up.
	// REGIONS are the page's parts whose places show a layout problem
	// (gaps, overlaps, overflow) that the terminal's picture can't.
	const REGIONS = {
		topbar: ".topbar", menubar: ".hud-menubar", playarea: "#play-area", stats: ".hud-stats",
		terminal: "#play", screen: "#play .xterm-screen", helper: ".hud-menu", report: ".hud-reportbox", log: ".hud-logbox",
		classic_bar: ".cl-bar", port: "#port-panel", playbar: ".playbar", feedback: "#feedback", footer: "body > .foot",
	};

	// regions is each shown part's box in CSS pixels, {x, y, w, h}, with
	// the page's scroll size and position, so an agent can read the
	// layout from the numbers.
	function regions() {
		const out = { page: { w: document.documentElement.scrollWidth, h: document.documentElement.scrollHeight,
			scroll_x: Math.round(scrollX), scroll_y: Math.round(scrollY) } };
		for (const [name, sel] of Object.entries(REGIONS)) {
			const e = document.querySelector(sel);
			if (!e || e.hidden || !e.getClientRects().length) continue;
			const r = e.getBoundingClientRect();
			out[name] = { x: Math.round(r.x), y: Math.round(r.y), w: Math.round(r.width), h: Math.round(r.height) };
		}
		return out;
	}

	class Feedback {
		constructor({ box, term = null, screen = null, helper = () => null, connected = () => false }) {
			this.box = box;
			this.text = box.querySelector("textarea");
			this.button = box.querySelector("button");
			this.status = box.querySelector("[role=status]");
			this.url = box.dataset.url;
			this.csrf = (box.querySelector("input[name=csrf]") || {}).value || "";
			this.connected = connected;
			this.term = term;
			this.screen = screen;
			this.helper = helper;
			this.out = ""; // the transcript
			this.button.addEventListener("click", () => this.send());
			// Show me: the very JSON a send would carry, the picture cut
			// to its size (it is a long data URL).
			const show = box.querySelector(".fbshow"), pre = box.querySelector(".fbjson");
			if (show && pre) {
				show.addEventListener("click", () => {
					const open = pre.hidden;
					pre.hidden = !open;
					show.setAttribute("aria-expanded", String(open));
					show.textContent = open ? "Hide" : "Show me";
					if (open) {
						const m = this.message(this.text.value.trim());
						if (m.picture) m.picture = "(a PNG, " + Math.round(m.picture.length * 3 / 4 / 1024) + " KB)";
						pre.textContent = JSON.stringify(m, null, 2);
					}
				});
			}
			this.text.addEventListener("keydown", (e) => {
				if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
					e.preventDefault();
					this.send();
				}
				// The box's keys stay here: Esc must not stop an errand.
				e.stopPropagation();
			});
		}

		// wrote keeps what the terminal was given, for the transcript.
		wrote(s) {
			this.out = (this.out + s).slice(-TRANSCRIPT);
		}

		// lines is the terminal's buffer as text: scrollback, then screen.
		lines() {
			const b = this.term.buffer.active, out = [];
			for (let i = Math.max(0, b.length - this.term.rows - 200); i < b.length; i++) {
				const l = b.getLine(i);
				out.push(l ? l.translateToString(true) : "");
			}
			return { lines: out, cursor: { x: b.cursorX, y: b.cursorY } };
		}

		state() {
			const t = this.term, h = this.helper();
			const scr = this.screen ? this.screen.querySelector(".xterm-screen") : null;
			return {
				url: location.href,
				at: new Date().toISOString(),
				connected: !!this.connected(),
				viewport: { w: innerWidth, h: innerHeight, dpr: devicePixelRatio },
				terminal: t ? { cols: t.cols, rows: t.rows, font_px: t.options.fontSize,
					w: scr ? scr.offsetWidth : 0, h: scr ? scr.offsetHeight : 0 } : null,
				screen: t ? this.lines() : null,
				transcript: this.out,
				helper: h ? h.snapshot() : null,
				picture: scr ? picture(scr) : "",
				regions: regions(),
			};
		}

		// message is what a send carries: the words and the page's state.
		message(body) {
			const h = this.helper();
			return Object.assign({ body, layout: h ? h.layoutName : "", skin: (h && h.skin) || "" }, this.state());
		}

		send() {
			const body = this.text.value.trim();
			if (!body) { this.say("Type something first."); return; }
			const msg = this.message(body);
			this.button.disabled = true;
			this.say("Sending…");
			fetch(this.url, {
				method: "POST", credentials: "same-origin",
				headers: { "Content-Type": "application/json", "X-CSRF-Token": this.csrf },
				body: JSON.stringify(msg),
			}).then((res) => res.text().then((t) => this.answer(t, res.status)),
				() => this.answer("", 0));
		}

		// answer takes the server's reply.
		answer(json, status) {
			this.button.disabled = false;
			let r = {};
			try { r = JSON.parse(json); } catch { /* shown as an error */ }
			if (!r.error && status === 403) r.error = "Refused: reload the page and try again.";
			if (!r.error && status === 0) r.error = "Couldn't reach the server.";
			// Over the day's limit: the server's words, or these.
			if (status === 429) r.error = r.error || "That's plenty for today, thanks.";
			if (r.id) {
				this.text.value = "";
				this.say("Thanks, saved (#" + r.id + ")");
			} else {
				this.say(r.error || "Couldn't save it.");
			}
		}

		say(s) { this.status.textContent = s; }
	}

	window.TwFeedback = Feedback;
	// Off the play page (the game's page) the box stands alone: no
	// terminal, no helper, no call. play.js wires it on the play page.
	document.addEventListener("DOMContentLoaded", () => {
		const box = document.getElementById("feedback");
		if (box && !document.getElementById("play")) new Feedback({ box });
		const open = document.getElementById("feedback-open"), dialog = document.getElementById("feedback-dialog");
		if (open && dialog) {
			// Close sits beside Send, after it: Feedback takes the box's
			// first button as Send.
			const close = document.createElement("button");
			close.className = "btn sm";
			close.type = "button";
			close.textContent = "Close";
			close.addEventListener("click", () => dialog.close());
			dialog.querySelector(".fbside button").after(close);
		}
		if (open && dialog) open.addEventListener("click", () => {
			dialog.showModal();
			dialog.querySelector("textarea").focus();
		});
	});
})();
