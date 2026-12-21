// The Bridge layout's comm panel (assist-bridge.js is the layout): the
// most important part of the screen, where the player sees what the
// computer heard and what it made of it. Top to bottom: what was
// ignored (dimmed, with why), the words as heard (live while spoken),
// the verdict, then the card: the plan's steps, the one-line confirm,
// the answer, or the errand under way; and what to say next. Idle, it
// lists a few phrases that fit where the ship is.
//
// Views arrive many times a second during a run, so each part of the
// panel is a slot drawn again only when its content changes (slot):
// what is new slides in once (br-in, assist-bridge.css) instead of
// flickering on every View.
(function () {
	"use strict";
	const { el } = window.TwHelperKit;
	const SEGMENTS = 20; // blocks in the run's progress bar

	// progressOf reads "3 of 10" out of an errand's progress, as the
	// HUD's bar does (assist-hud-data.js), or null.
	function progressOf(text) {
		const m = /(\d[\d,]*)\s+of\s+(\d[\d,]*)/.exec(text || "");
		if (!m) return null;
		const done = Number(m[1].replace(/,/g, "")), all = Number(m[2].replace(/,/g, ""));
		return all > 0 ? Math.min(1, done / all) : null;
	}

	const quote = (s) => "\u201C" + s + "\u201D";

	// say is a phrase to speak, as a pill: what you can say is never a
	// button here (no clicking on the bridge).
	function say(text, cls, more) {
		const p = el("span", "br-say " + (cls || ""), quote(text));
		if (more) p.append(el("em", "", more));
		return p;
	}

	class Comm {
		constructor() {
			this.node = el("section", "assist-bridge br-win br-comm");
			this.node.setAttribute("aria-label", "Comm");
			this.node.setAttribute("aria-live", "polite");
			const title = el("div", "br-title");
			this.state = el("span", "br-state");
			title.append(el("span", "br-name", "Comm"), el("span", "br-fill"), this.state);
			const body = el("div", "br-commbody");
			this.slots = {};
			for (const name of ["overheard", "heard", "pipe", "card", "run", "next", "phrases", "last"]) {
				const s = el("div", "br-slot br-" + name);
				s.hidden = true;
				this.slots[name] = { node: s, key: null };
				body.append(s);
			}
			this.node.append(title, body);
		}

		// slot shows build()'s nodes in a slot when key changes; a null
		// key hides it. New content slides in once.
		slot(name, key, build) {
			const s = this.slots[name];
			if (key === s.key) return;
			s.key = key;
			s.node.hidden = key === null;
			if (key === null) { s.node.replaceChildren(); return; }
			const kids = build().filter(Boolean);
			for (const k of kids) k.classList.add("br-in");
			s.node.replaceChildren(...kids);
		}

		// render draws the panel from the layout's state (assist-bridge.js
		// state()): {mode, conv, heard, hearing, interim, phrases, last,
		// running, title}.
		render(st) {
			this.state.textContent = st.title;
			this.node.dataset.phase = st.conv ? st.conv.phase : st.mode;
			const ign = st.heard;
			this.slot("overheard", ign.length ? JSON.stringify(ign) : null, () => {
				const ol = el("ol", "br-ignored");
				for (const h of ign) {
					const li = el("li", "", quote(h.text));
					li.append(el("span", "", "Ignored \u00B7 " + h.why));
					ol.append(li);
				}
				return [ol];
			});
			this.heard(st);
			this.pipe(st);
			this.card(st);
			this.run(st);
			this.next(st);
			const idle = st.mode === "idle" && !st.hearing && !st.interim;
			this.slot("phrases", idle ? JSON.stringify(st.phrases) : null, () => {
				const ul = el("div", "br-phrases");
				for (const p of st.phrases) ul.append(say(p.say, p.cls, p.more));
				return [el("div", "br-sub", "You can say"), ul];
			});
			const last = st.mode === "idle" && st.last ? st.last : null;
			this.slot("last", last ? JSON.stringify(last) : null, () =>
				[el("div", "br-lastnote " + (last.kind || ""), last.note)]);
		}

		// heard is the words: the live interim transcript while the
		// player speaks, then the utterance being acted on.
		heard(st) {
			const c = st.conv;
			if (st.interim) {
				// Live: drawn every time, no slide (it changes word by word).
				const s = this.slots.heard;
				s.key = "interim";
				s.node.hidden = false;
				const q = el("div", "br-said live", quote(st.interim));
				s.node.replaceChildren(q);
				return;
			}
			const said = st.hearing || (c && c.said) || "";
			this.slot("heard", said ? "said:" + said + (st.mode === "engaged" ? ":small" : "") : null, () =>
				[el("div", "br-said" + (st.hearing ? " hearing" : ""), quote(said))]);
		}

		// pipe is the verdict, step by step: heard, what kind of order,
		// where it stands.
		pipe(st) {
			const c = st.conv;
			let steps = null;
			if (st.hearing) steps = [["now", "Heard"], ["wait", "Deciding\u2026"]];
			else if (c) {
				const kind = { plan: "Plan", question: "Question", confirm: "Quick order", quick: "Quick order" }[c.kind] || c.kind;
				const now = {
					plotting: ["now", "Plotting\u2026"], plan: ["now", "Your orders"], failed: ["bad", "No plan"],
					confirm: ["now", "Confirm"], asking: ["now", "Consulting\u2026"], answer: ["ok", "Answered"],
					engaged: c.stopping ? ["bad", "All stop"] : ["now", "Engaged"],
				}[c.phase];
				steps = [["ok", "Heard"], ["ok", kind], now].filter(Boolean);
				if (c.error) steps.push(["bad", c.error]);
			}
			this.slot("pipe", steps ? JSON.stringify(steps) : null, () => {
				const row = el("div", "br-pipeline");
				for (const [k, t] of steps) row.append(el("span", "br-pip br-" + k, (k === "ok" ? "\u2713 " : k === "now" ? "\u25B6 " : k === "bad" ? "\u2715 " : "") + t));
				return [row];
			});
		}

		// card is the body: the plan's steps (the model's latest reply),
		// the confirm line, or the answer.
		card(st) {
			const c = st.conv;
			let key = null, build = null;
			if (c && c.kind === "plan" && (c.phase === "plotting" || c.phase === "plan" || c.phase === "engaged")) {
				const replot = c.phase === "plotting";
				// A scene's steps are the plan's words, lit in step with the
				// viewscreen (markSteps); without one, the model's reply.
				const sc = !replot && st.scene && st.scene.steps && st.scene.steps.length ? st.scene : null;
				key = JSON.stringify([c.phase === "engaged" ? "plan" : c.phase, c.steps || "", replot ? c.progress || "" : "", sc ? sc.id : ""]);
				build = () => {
					const card = el("div", "br-card br-plan" + (replot ? " plotting" : ""));
					// A predicted failure is the headline, not a last step.
					if (sc && sc.fails) card.append(el("p", "br-fails", "This won\u2019t work: " + sc.fails));
					if (sc) card.append(...this.sceneSteps(sc));
					else if (c.steps) card.append(window.TwMarkdown.render([c.steps]));
					if (replot) card.append(el("div", "br-plotting", c.progress || (c.steps ? "Plotting the change\u2026" : "Plotting a course\u2026")));
					return [card];
				};
			} else if (c && c.phase === "failed") {
				key = "failed:" + c.text;
				build = () => [el("div", "br-card br-failed", c.text || "No plan.")];
			} else if (c && c.kind === "confirm") {
				key = "confirm:" + c.line + (c.say || "");
				build = () => {
					const card = el("div", "br-card br-confirm");
					card.append(el("p", "br-confirmline", c.line));
					if (c.label) card.append(el("p", "br-cdetail", c.label));
					return [card];
				};
			} else if (c && c.kind === "question") {
				const r = c.answer;
				key = c.phase + ":" + (r ? JSON.stringify(r) : "");
				build = () => {
					const card = el("div", "br-card br-answer" + (r ? "" : " plotting"));
					if (!r) { card.append(el("div", "br-plotting", "Consulting the library\u2026")); return [card]; }
					if (r.markdown) card.append(window.TwMarkdown.render(r.rows));
					else for (const row of r.rows || []) card.append(el("p", "md-p", String(row).replace(/\t/g, "  ")));
					const links = window.TwHelperKit.reportLinks(r, "br-links");
					if (links) card.append(links);
					return [card];
				};
			} else if (c && c.say) {
				key = "say:" + c.say;
				build = () => [el("div", "br-card br-reply", c.say)];
			}
			this.slot("card", key, build);
		}

		// sceneSteps lists a scene's steps, and what it couldn't predict.
		sceneSteps(sc) {
			const ol = el("ol", "md-list br-steps");
			this.stepEls = sc.steps.map((s) => { const li = el("li", "", s.text); ol.append(li); return li; });
			if (this.stepMark) this.markSteps(...this.stepMark);
			return [ol, sc.unknown ? el("p", "br-unknown", "Can\u2019t predict: " + sc.unknown) : null].filter(Boolean);
		}

		// markSteps lights the step the viewscreen is playing (live) and
		// ticks the ones done; bridge-scene.js calls it as they change.
		markSteps(live, done) {
			this.stepMark = [live, done];
			(this.stepEls || []).forEach((li, i) => {
				li.classList.toggle("br-live", i === live && !done[i]);
				li.classList.toggle("br-done", !!done[i]);
			});
		}

		// run is the errand under way: what, how far, a segmented bar.
		// Redrawn in place, not slid in: its progress changes often.
		run(st) {
			const r = st.running;
			const s = this.slots.run;
			if (!r) { if (s.key !== null) { s.key = null; s.node.hidden = true; s.node.replaceChildren(); } return; }
			if (s.key === null) {
				s.key = "run";
				s.node.hidden = false;
				this.runBox = {
					label: el("div", "br-rlabel"), progress: el("div", "br-rprogress"), bar: el("div", "br-bar"),
				};
				for (let i = 0; i < SEGMENTS; i++) this.runBox.bar.append(el("span"));
				const box = el("div", "br-running br-in");
				box.append(this.runBox.label, this.runBox.progress, this.runBox.bar);
				s.node.replaceChildren(box);
			}
			const b = this.runBox;
			b.label.textContent = r.label;
			b.progress.textContent = r.stopping ? "Stopping after this step." : (r.progress || "");
			const p = progressOf(r.progress);
			b.bar.classList.toggle("busy", p === null);
			const on = p === null ? 0 : Math.round(p * SEGMENTS);
			[...b.bar.children].forEach((x, i) => x.classList.toggle("on", i < on));
		}

		// next is what to say now.
		next(st) {
			const c = st.conv;
			let says = null;
			if (st.mode === "engaged") says = [["Stop", "c-red"]];
			else if (c && c.kind === "plan" && c.phase === "plan") says = [["Engage", "c-orange"], ["Change it: \u2026", "c-lilac"], ["Belay that", "c-red"]];
			else if (c && c.kind === "plan" && c.phase === "failed") says = [["Change it: \u2026", "c-lilac"], ["Belay that", "c-red"]];
			else if (c && c.kind === "confirm") says = [["Engage", "c-orange"], ["Belay that", "c-red"]];
			else if (c && c.kind === "question" && c.phase === "answer") says = [["Never mind", "c-red"]];
			this.slot("next", says ? JSON.stringify(says) : null, () => {
				const row = el("div", "br-nextrow");
				for (const [t, cls] of says) row.append(say(t, cls));
				return [row];
			});
		}
	}

	window.TwBridgeComm = Comm;
	window.TwBridgeComm.progressOf = progressOf;
})();
