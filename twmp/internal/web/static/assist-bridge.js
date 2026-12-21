// The "bridge" layout for the built-in helper (assist.js is the
// controller): Kelvin Helper as a starship's bridge, voice first, in
// LCARS (docs/bridge.md). No buttons: the player speaks, the computer
// answers in the comm panel (assist-bridge-comm.js), and orders become
// the same Inputs the HUD's buttons send (assist-bridge-orders.js).
//
// Three modes, animated into each other, never swapped:
//   idle      the viewscreen (the sector map) large, the terminal small
//             under it, the comm panel with phrases that fit here
//   planning  the comm panel holds the exchange: words, verdict, plan
//   engaged   the terminal centre stage at the game's own size, the
//             comm panel a strip with the errand under way and "stop"
// A mode change moves the panels' grid areas inside a View Transition
// (document.startViewTransition), so the terminal grows from its corner
// to the centre and back; without one, a CSS keyframe does a simpler
// version. Reduced motion: no movement at all.
//
// Each fact once: the sector, turns and credits are in the top band
// only. The voice is TwBridgeVoice (bridge-voice.js), started on mount
// and stopped on unmount; without it the foot band says so and the
// layout still shows what the helper does.
(function () {
	"use strict";

	// dbg records what the layout did, for the server's debug log.
	const dbg = (kind, data) => { if (window.TwBridgeDebug) window.TwBridgeDebug.log(kind, data); };
	const { el, items, usable, section } = window.TwHelperKit;
	const Comm = window.TwBridgeComm;
	const Orders = window.TwBridgeOrders;
	const reduced = matchMedia("(prefers-reduced-motion: reduce)");
	const MODES = ["idle", "planning", "engaged"];
	const SLOW = 700; // ms: the mode change, the slowest motion token
	const WAVE = 18; // bars in the mic's wave
	const MAP_ROOM = 260; // px the viewscreen keeps over the small terminal
	const COMM_ROOM = 330; // planning with a scene: the comm column over the small terminal
	const MIC = { off: "Mic off", listening: "Listening", muted: "Muted", denied: "Mic blocked",
		unsupported: "No speech here", unavailable: "Voice unavailable" };

	const n = (x) => (x === undefined || x === null ? "-" : Number(x).toLocaleString());

	// speech turns an item's label into words to say: "Pair ⇄ 3" is
	// "pair with 3".
	function speech(label) {
		return String(label || "").replace(/\s*\u21C4\s*/g, " with ").replace(/[^\p{L}\p{N}\s,'?:-]/gu, "")
			.replace(/\s+/g, " ").trim().toLowerCase();
	}

	class BridgeLayout {
		constructor(h, { area, crt }) {
			this.h = h;
			this.area = area;
			this.crt = crt;
			this.term = crt.querySelector("#term");
			this.mode = "idle";
			this.interim = "";
			this.micState = "off";
			this.orders = new Orders(h, () => this.h.render());
			this.comm = new Comm();
			this.top = el("div", "assist-bridge br-band br-top");
			this.facts = el("span", "br-facts");
			this.top.append(el("span", "br-pill c-lilac", "Bridge"), el("span", "br-fill"), this.facts);
			this.screen = el("section", "assist-bridge br-win br-screen");
			this.screen.setAttribute("aria-label", "Viewscreen");
			const st = el("div", "br-title");
			st.append(el("span", "br-name", "Viewscreen"), el("span", "br-fill"));
			this.mapBox = el("div", "br-mapbox");
			this.map = new window.TwSectorMap();
			// View.scene, when there is one, plays on the viewscreen in the
			// map's place (bridge-scene.js); its step marks light the plan's
			// words in the comm panel.
			this.scene = window.TwBridgeScene ? new window.TwBridgeScene({ onStep: (live, done) => this.comm.markSteps(live, done) }) : null;
			this.sceneOn = false;
			this.screen.append(st, this.mapBox);
			this.foot = el("div", "assist-bridge br-band br-foot");
			this.mic = el("span", "br-mic");
			this.micDot = el("span", "br-dot");
			this.micText = el("span", "", MIC.off);
			this.mic.append(this.micDot, this.micText);
			this.wave = el("span", "br-wave");
			this.wave.setAttribute("aria-hidden", "true");
			this.bars = [];
			for (let i = 0; i < WAVE; i++) { const b = el("i"); this.bars.push(b); this.wave.append(b); }
			this.hint = el("span", "br-hint");
			this.modePill = el("span", "br-pill c-orange br-modepill");
			this.foot.append(this.mic, this.wave, el("span", "br-fill"), this.hint, this.modePill);
			this.termBar = el("div", "br-termbar");
			this.termBar.append(el("span", "br-name", "Main viewer"), el("span", "br-fill"));
			for (const p of this.panes()) p.hidden = true;
			area.append(this.top, this.comm.node, this.screen, this.foot);
			// For testing and the coordinator's console: the live layout,
			// so voice can be faked (twBridge.orders.hear("..."), .stop()).
			window.twBridge = this;
		}

		panes() { return [this.top, this.comm.node, this.screen, this.foot]; }
		// The skin goes on the play area too, so its palette reaches the
		// terminal's frame (assist-bridge.css).
		roots() { return [...this.panes(), this.area]; }

		mount() {
			for (const p of this.panes()) p.hidden = false;
			this.term.before(this.termBar);
			this.area.classList.add("withbridge", "br-" + this.mode);
			if (window.TwBridgeDebug) window.TwBridgeDebug.init();
			this.startVoice();
			this.refit();
		}

		unmount() {
			if (this.voice) { try { this.voice.stop(); } catch (err) { console.error("bridge: voice stop", err); } }
			this.voice = null;
			this.orders.abort();
			for (const p of this.panes()) p.hidden = true;
			this.termBar.remove();
			for (const c of [...this.area.classList]) {
				if (c.startsWith("skin-") || c.startsWith("br-") || c === "withbridge") this.area.classList.remove(c);
			}
			this.area.style.removeProperty("--term-reserve");
			this.wide = false; // its class went with the others
			this.refit();
		}

		// startVoice owns the mic while the layout is up; it fails soft.
		startVoice() {
			const Voice = window.TwBridgeVoice;
			if (!Voice) { this.setMic("unavailable"); return; }
			try {
				this.voice = new Voice({
					onState: (s) => { dbg("mic", s); this.setMic(s); },
					onLevel: (l) => this.level(l),
					onInterim: (t) => { this.interim = String(t || ""); this.drawComm(); },
					onUtterance: (t, o) => { dbg("utterance", { text: t, opts: o }); this.interim = ""; this.orders.hear(t, o); },
					onStop: () => {
						dbg("voice stop");
						this.interim = "";
						if (window.TwBridgeTones) window.TwBridgeTones.play("stopped");
						this.orders.stop();
					},
					onEngage: () => { dbg("voice engage"); this.interim = ""; this.orders.engage("engage"); },
					engageArmed: () => this.orders.engageArmed(),
				});
				this.voice.start();
				this.setMic(this.voice.state || "listening");
			} catch (err) {
				console.error("bridge: voice", err);
				dbg("voice error", String(err));
				this.voice = null;
				this.setMic("unavailable");
			}
		}

		setMic(s) {
			this.micState = s;
			this.mic.dataset.state = s;
			this.micText.textContent = MIC[s] || s;
			this.hint.textContent = s === "listening" ? "Say \u201Cmute\u201D to stop listening" :
				s === "muted" ? "Say \u201Cunmute\u201D to listen" : s === "denied" ? "Allow the microphone for this site" : "";
			if (s !== "listening") this.level(0);
		}

		// level draws the mic level as a wave scrolling left: the voice
		// smooths it (fast attack, slow release), so this only shows it.
		level(l) {
			const v = Math.max(0, Math.min(1, Number(l) || 0));
			for (let i = 0; i < this.bars.length - 1; i++) this.bars[i].style.height = this.bars[i + 1].style.height;
			this.bars[this.bars.length - 1].style.height = Math.round(3 + v * 21) + "px";
		}

		key() { return false; } // keys are the game's; Esc stops (assist.js)

		refit() {
			// play.js fits on resize; its fill counts the bands, so keep
			// their height as the room reserved beside the terminal.
			window.dispatchEvent(new Event("resize"));
			requestAnimationFrame(() => this.reserve());
		}

		// reserve sets --term-reserve to what the grid's other rows take
		// in the terminal's column, so its font fits the height left.
		reserve() {
			if (!this.area.classList.contains("withbridge")) return;
			const gap = parseFloat(getComputedStyle(this.area).rowGap) || 0;
			let r = this.top.offsetHeight + this.foot.offsetHeight + gap * 3;
			// Idle and planning: the viewscreen keeps room for its map
			// (a constant: measuring it would chase the terminal's size).
			// Planning a scene (br-wide): the terminal shares a narrow column
			// with the comm panel, which keeps its room.
			if (this.wide) r += COMM_ROOM + gap;
			else if (this.mode !== "engaged") r += MAP_ROOM + gap;
			const px = Math.ceil(r) + "px";
			if (this.area.style.getPropertyValue("--term-reserve") === px) return;
			this.area.style.setProperty("--term-reserve", px);
			window.dispatchEvent(new Event("resize"));
		}

		modeOf(v) {
			const c = this.orders.conv;
			if ((v && v.running && !v.offline) || this.orders.underway()) return "engaged";
			if (c || this.orders.hearing) return "planning";
			return "idle";
		}

		// snapshot is Bridge's side of a feedback report: what it heard,
		// what it made of it, and what it did lately.
		snapshot() {
			const o = this.orders;
			return {
				mode: this.mode, mic: this.micState || "", hearing: o.hearing, conv: o.conv, last: o.last, heard: o.heard,
				events: window.TwBridgeDebug ? window.TwBridgeDebug.recent() : [],
			};
		}

		// setMode moves the panels to the new mode's places, animated.
		// scene: a scene is showing; planning one, the viewscreen takes
		// the big region (br-wide) and the comm panel a column.
		setMode(mode, scene) {
			const wide = !!scene && mode === "planning";
			if (mode === this.mode && wide === !!this.wide) return;
			dbg("mode", { from: this.mode, to: mode, wide });
			// The mode is the new one from now, so Views arriving while the
			// panels move don't start the move again; apply reads it.
			this.mode = mode;
			this.wide = wide;
			const apply = () => {
				for (const m of MODES) this.area.classList.toggle("br-" + m, m === this.mode);
				this.area.classList.toggle("br-wide", this.wide);
				window.dispatchEvent(new Event("resize")); // fit the terminal in its new place now
			};
			if (this.vt || reduced.matches) {
				// Already moving (or no motion wanted): go straight there.
				if (this.vt) this.vt.skipTransition();
				apply();
				this.refit();
				return;
			}
			if (document.startViewTransition) {
				const vt = this.vt = document.startViewTransition(apply);
				vt.finished.finally(() => { if (this.vt === vt) this.vt = null; this.refit(); });
				return;
			}
			// No View Transitions: the panels take their places and a
			// keyframe (br-shift) grows them in.
			apply();
			this.area.classList.add("br-shift");
			clearTimeout(this.shiftTimer);
			this.shiftTimer = setTimeout(() => this.area.classList.remove("br-shift"), SLOW);
			this.refit();
		}

		render() {
			const v = this.h.view;
			this.orders.session.sawView(v);
			this.orders.track(v);
			this.facts.replaceChildren(...this.factsOf(v));
			const sc = this.scene && v && v.scene && !v.offline ? v.scene : null;
			this.setMode(this.modeOf(v), sc);
			this.drawScreen(v, sc);
			this.cue(v);
			this.drawComm();
		}

		// drawScreen is the viewscreen: the scene (previewed while
		// planning, followed live once engaged) or else the sector map.
		drawScreen(v, sc) {
			if (sc) {
				this.scene.show(sc, this.mode === "engaged" ? "live" : "preview", v);
				if (this.scene.node.parentNode !== this.mapBox) this.mapBox.replaceChildren(this.scene.node);
			} else {
				if (this.scene) this.scene.hide();
				const map = this.map.render(v);
				if (map && map.parentNode !== this.mapBox) this.mapBox.replaceChildren(map);
				if (!map) this.mapBox.replaceChildren(el("p", "br-wait", v && v.offline ? "Not in a call." : "Sensors waiting for the game."));
			}
			this.sceneOn = !!sc;
		}

		// cue sounds a tone when the conversation or the mode moves on
		// (bridge-tones.js); chatter that was ignored makes no sound.
		cue(v) {
			const tone = (n) => window.TwBridgeTones && window.TwBridgeTones.play(n);
			const c = this.orders.conv;
			const phase = c ? c.phase : "";
			if (phase !== this.cuePhase) {
				if (phase === "plotting" || phase === "asking") tone("working");
				else if (phase === "plan" || phase === "confirm" || phase === "answer") tone("ready");
				else if (phase === "failed") tone("alert");
				this.cuePhase = phase;
			}
			if (this.mode !== this.cueMode) {
				if (this.mode === "engaged") tone("engaged");
				this.cueMode = this.mode;
			}
			const failed = v && v.note_kind === "failed" ? v.note || "" : "";
			if (failed && failed !== this.cueFailed) tone("alert");
			this.cueFailed = failed;
		}

		drawComm() {
			const v = this.h.view, o = this.orders;
			const running = v && v.running && !v.offline ? v.running : null;
			this.area.classList.toggle("br-armed", o.engageArmed());
			this.modePill.textContent = { idle: "Standing by", planning: "Planning", engaged: "Engaged" }[this.mode];
			this.comm.render({
				mode: this.mode, conv: o.conv, heard: o.heard, hearing: o.hearing, interim: this.interim,
				phrases: this.phrases(v), last: o.last, running, title: this.titleOf(v, running), scene: this.sceneOn && v ? v.scene : null,
			});
		}

		titleOf(v, running) {
			const c = this.orders.conv;
			if (running) return running.stopping ? "All stop" : "Engaged";
			if (this.interim) return "Receiving";
			if (this.orders.hearing) return "Deciding";
			if (c) {
				return { plotting: "Plotting", plan: "Plan ready \u00B7 awaiting orders", failed: "No plan", confirm: "Confirm order",
					asking: "Consulting", answer: "Answer", engaged: "Engaged" }[c.phase] || "";
			}
			if (!v) return "Waiting for the game";
			if (v.offline) return "Not in a call";
			return v.ready ? "Standing by" : "The game is asking";
		}

		// factsOf is the top band: where the ship is and what it has,
		// each said once.
		factsOf(v) {
			const s = (v && v.ship) || {};
			const sector = s.sector || (v && v.sector);
			const out = [];
			const fact = (label, val, cls) => {
				const f = el("span", "br-fact " + (cls || ""));
				f.append(el("b", "", label), " " + val);
				out.push(f);
			};
			fact("Sector", sector ? String(sector) : "-", "br-sector");
			fact("Turns", n(s.turns));
			fact("Credits", n(s.credits));
			if (s.holds !== undefined) fact("Holds", n(s.holds_empty) + " / " + n(s.holds) + " free");
			if (v && v.port && v.port.name) fact("Port", v.port.name + (v.port.kind ? " " + v.port.kind : ""));
			return out;
		}

		// phrases are a few things to say that fit here: what the View
		// marks likely and the "here" items, then any goal and a question.
		phrases(v) {
			if (!v || v.offline) return [];
			// The game's own prompt: answer it as you would a person.
			if (!v.ready && !v.running) {
				return [
					{ say: "Continue", more: "at a pause", cls: "likely" },
					{ say: "Yes \u00B7 No", more: "to a question", cls: "likely" },
					{ say: "Your answer", more: "a name, a number: say it", cls: "ask" },
				];
			}
			const out = [], seen = new Set();
			const here = (section(v, "here") || {}).items || [];
			for (const it of [...items(v).filter((x) => x.likely), ...here]) {
				if (out.length >= 4 || seen.has(it.id) || !usable(v, it) || window.TwBridgeOrders.plumbing(it.id)) continue;
				seen.add(it.id);
				const say = speech(it.label);
				if (say) out.push({ say, more: it.detail || "", cls: "likely" });
			}
			out.push({ say: "Computer, \u2026", more: "any goal: explore a few sectors, trading as you go", cls: "ask" });
			out.push({ say: "What\u2019s at \u2026?", more: "a question about the game", cls: "ask" });
			return out;
		}
	}

	BridgeLayout.skins = ["lcars"];
	BridgeLayout.statusLine = false;

	(window.TwHelperLayouts ||= {}).bridge = BridgeLayout;
})();
