// The Bridge layout's orders (assist-bridge.js is the layout): what the
// player said becomes one of the Inputs the HUD's buttons send
// (docs/bridge.md, The loop; Quick orders and plans). Each finished
// utterance goes to the classifier (POST /account/bridge/hear) with the
// View's items; its verdict picks the Input:
//
//   quick     h.run(item, answers); with "confirm", shown first and run
//             on "engage"
//   plan      item "ask" (New script) with the words
//   change    item "draft:change" with the words ("ask" with no draft)
//   approve   "draft:run", or the quick order waiting (also onEngage)
//   question  item "question" with the words
//   keys      typed into the game, at its own prompt (or one key that
//             only shows something, I D V, at the command prompt); a
//             plan heard there comes with keys that back out of it first
//
// With any kind the verdict may carry "remember": a standing order the
// player gave for the session, kept in TwBridgeSession and sent with
// every utterance and every plan's goal.
//   ignore    a dimmed line saying why
//
// Stop ("stop", "belay that", Esc) bumps an epoch and aborts the
// request in flight, so an answer that comes back late can't act, then
// sends Kelvin's Stop, or drops the plan on screen.
//
// conv is the exchange on screen: {kind, phase, said, ...}. kind is
// plan, question, confirm or quick; phase is plotting, plan, failed,
// confirm, asking, answer or engaged. The plan's steps are copied out
// of the View's report as they arrive: the next Input clears it.
(function () {
	"use strict";

	// dbg records what the orders did, for the server's debug log.
	const dbg = (kind, data) => { if (window.TwBridgeDebug) window.TwBridgeDebug.log(kind, data); };
	const { items, usable, asksOf } = window.TwHelperKit;
	const KEEP_HEARD = 3; // ignored lines kept on screen
	const BEFORE_MS = 8000; // an ignored fragment may be finished this long after

	// hearRequest asks the classifier. The CSRF token is the one the
	// page's helper pickers carry for their own POSTs (assist-prefs.js),
	// sent the way feedback.js sends its JSON.
	function hearRequest(body, signal) {
		const picks = document.getElementById("helper-picks");
		const csrf = (picks && picks.dataset.csrf) || "";
		return fetch("/account/bridge/hear", {
			method: "POST", credentials: "same-origin", signal,
			headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf },
			body: JSON.stringify(body),
		}).then((r) => (r.ok ? r.json() : { kind: "ignore", why: "the computer didn't answer (" + r.status + ")" }));
	}

	const find = (v, id) => items(v).find((it) => it.id === id);

	// latestReply is the model's last line in a script's chat, or null.
	function latestReply(r) {
		const chat = r && Array.isArray(r.chat) ? r.chat : [];
		for (let i = chat.length - 1; i >= 0; i--) if (chat[i].from === "claude") return chat[i];
		return null;
	}

	// answersFor puts the words in the item's one long question (Goal,
	// Change, Question) and takes the default for the rest.
	function answersFor(it, text) {
		const asks = asksOf(it);
		let at = asks.findIndex((a) => a.long || /^(goal|change|question)$/i.test(a.prompt || ""));
		if (at < 0) at = 0;
		return asks.map((a, i) => (i === at ? text : ""));
	}

	// SCREEN_LINES is how much of the game's screen the classifier reads
	// when the game is asking: the question and a little before it.
	const SCREEN_LINES = 8;
	// QUICK_KEYS answer the game's commonest prompts without a model call.
	const QUICK_KEYS = {
		"continue": "\r", "next": "\r", "ok": "\r", "okay": "\r", "enter": "\r", "press enter": "\r", "go on": "\r", "carry on": "\r",
		"yes": "y", "yeah": "y", "yep": "y", "no": "n", "nope": "n",
		"space": " ", "hit space": " ", "press space": " ", "it s space": " ", "hit enter": "\r",
		"next one": "\r", "keep going": "\r", "move on": "\r", "skip": "\r", "skip it": "\r",
	};
	// TO_GAME is "get me past all this": Enter at every pause until the
	// game asks something real or the helper is ready.
	const TO_GAME = /^(?:(?:continue|go|skip|get|take me|jump)(?: on| ahead| me)? (?:in)?to the game|skip (?:all )?(?:this|that|the intro|the news|ahead|to the game)|get me in(?:to the game)?)$/;
	// PRESS is "type B", "press enter": one key at any prompt, the
	// command prompt included, as if typed. PRESS_END is the same at
	// the end of something longer ("yes you do, press the I key"),
	// unless the words before it say not to; only keys that show
	// something (I, D, V) or answer a pause, since "I'll hit you" isn't
	// a key.
	const PRESS = /^(?:type|press|hit|push|key)\s+(?:the\s+)?(?:letter\s+|key\s+)?(.+?)(?:\s+key)?$/;
	const PRESS_END = /\b(?:type|press|hit|push)\s+(?:the\s+)?(?:letter\s+|key\s+)?([idv]|eye|enter|return|space)(?:\s+key)?$/;
	const DONT = /\b(?:don t|dont|do not|never|not)\b/;
	const NAMED_KEYS = { enter: "\r", return: "\r", space: " ", "space bar": " ", spacebar: " ", escape: "\x1b", yes: "y", no: "n",
		bee: "b", be: "b", see: "c", sea: "c", why: "y", you: "u", are: "r", eye: "i", oh: "o", queue: "q", tea: "t", jay: "j", kay: "k" };
	const FEEDBACK_WAIT_MS = 30000;
	// sameGoal: two plan goals that ask for the same thing, as the
	// classifier words a repeated order (case, punctuation and "more"
	// aside).
	const goalKey = (g) => String(g || "").toLowerCase().replace(/\bmore\b/g, "").replace(/[^a-z0-9]+/g, " ").trim();
	const sameGoal = (a, b) => !!goalKey(a) && goalKey(a) === goalKey(b);
	const norm = (t) => String(t || "").toLowerCase().replace(/[^a-z ]+/g, " ").replace(/\s+/g, " ").trim();

	// FEEDBACK is the player's spoken feedback on Bridge itself:
	// "feedback, the map is too small" (with or without "computer").
	const FEEDBACK = /^(?:computer[\s,.]+)?feed ?back\b[\s,.:;-]*(.+)$/i;

	// GRACE_MS is how long an order counts as under way before the core
	// shows it running: Views arrive in between (the draft's report
	// cleared, say) that show nothing running yet.
	const GRACE_MS = 4000;

	// plumbing is Kelvin's script machinery: Bridge drives it from the
	// kinds of utterance (a plan is New script, a change is Change draft,
	// engage is Run draft), so the player never names it and the
	// classifier never sees it.
	const PLUMBING = new Set(["ask", "change", "question", "scriptsrc"]);
	// answerText is an answer report as plain lines, for the classifier.
	const answerText = (r) => [r.title || "", ...(r.rows || []).map((x) => (typeof x === "string" ? x : JSON.stringify(x)))]
		.join("\n").slice(0, 1800);
	const plumbing = (id) => PLUMBING.has(id) || String(id).startsWith("draft:");

	class Orders {
		// h is the helper (assist.js); redraw draws the layout again.
		constructor(h, redraw) {
			this.h = h;
			this.redraw = redraw;
			this.conv = null;
			this.heard = []; // [{text, why}] ignored, newest last
			this.hearing = ""; // the utterance the classifier is deciding
			this.last = null; // {note, kind}: how the last exchange ended
			this.epoch = 0;
			// What happened this session, for the classifier and the answerer.
			this.session = new window.TwBridgeSession();
			this.ctrl = null;
		}

		// underway: an order was sent and its run hasn't ended: it is
		// running, or it hasn't been seen running yet but was sent lately.
		underway() {
			const c = this.conv;
			if (!c || c.phase !== "engaged") return false;
			if (this.h.busy()) return true;
			return !c.sawRun && Date.now() - (c.at || 0) < GRACE_MS;
		}

		// launched marks conv as just sent, and draws again once the grace
		// is over, in case no View comes to end it.
		launched(c) {
			c.at = Date.now();
			c.sawRun = false;
			setTimeout(() => this.redraw(), GRACE_MS + 100);
		}

		// engageArmed: a plan or a quick order's confirm waits on screen.
		engageArmed() {
			const c = this.conv;
			return !!(c && ((c.kind === "plan" && c.phase === "plan") || (c.kind === "confirm" && c.phase === "confirm")));
		}

		// answerShown: what is on screen is an answer, not a plan.
		answerShown() {
			const c = this.conv;
			return !!(c && c.kind === "question" && c.phase === "answer" && c.answer);
		}

		abort() {
			if (this.ctrl) this.ctrl.abort();
			this.ctrl = null;
		}

		// mode is what the classifier is told is on screen.
		// "prompt": the helper isn't ready, so the game itself is asking
		// something (a pause, the login's questions) and words answer it.
		// An answer on screen waits for nothing: idle, with the answer
		// sent alongside (an "engage" then didn't approve it).
		mode(v) {
			if (v && v.running) return "running";
			if (this.answerShown()) return v && !v.ready && !v.offline ? "prompt" : "idle";
			if (this.conv) return "planning";
			return v && !v.ready && !v.offline ? "prompt" : "idle";
		}

		// offered is the View's items the classifier may pick from: those
		// that can run now, once each.
		offered(v) {
			const seen = new Set();
			const out = [];
			for (const it of items(v)) {
				if (!usable(v, it) || seen.has(it.id) || plumbing(it.id)) continue;
				seen.add(it.id);
				// The asks as the core sent them: labels and search too, so
				// the server can check an answer picked by label or found
				// by searching.
				out.push({ id: it.id, label: it.label, detail: it.detail || "", more: it.more || "",
					asks: asksOf(it).map((a) => ({ prompt: a.prompt || "", choices: a.choices || [], labels: a.labels || [],
						default: a.default || "", search: !!a.search })) });
			}
			return out;
		}

		// hear takes a finished utterance.
		hear(text, opts) {
			text = String(text || "").trim();
			if (!text) return;
			// "feedback" said alone, then a breath: the next words are it.
			if (this.feedbackAt && Date.now() - this.feedbackAt < FEEDBACK_WAIT_MS) {
				this.feedbackAt = 0;
				this.feedback(text);
				return;
			}
			if (/^(?:computer[\s,.]+)?feed ?back[\s,.:;-]*$/i.test(text)) {
				this.feedbackAt = Date.now();
				this.last = { note: "Listening for your feedback\u2026", kind: "" };
				this.redraw();
				return;
			}
			const fb = FEEDBACK.exec(text);
			if (fb) { this.feedback(fb[1].trim()); return; }
			const v = this.h.view;
			if (!v || v.offline) { this.ignore(text, "not in a call"); return; }
			// The game's commonest prompts are answered here, at once.
			const said = norm(text);
			if (this.mode(v) === "prompt" && TO_GAME.test(said)) { this.advance(text); return; }
			const now = this.mode(v) === "prompt" && QUICK_KEYS[said];
			if (now) { dbg("local keys", { text, keys: now }); this.typed(text, now); return; }
			const press = this.mode(v) !== "running" && (PRESS.exec(said) || (!DONT.test(said) && PRESS_END.exec(said)));
			if (press) {
				const k = NAMED_KEYS[press[1]] || (/^[a-z0-9]$/.test(press[1]) ? press[1] : "");
				if (k) { dbg("local keys", { text, keys: k }); this.typed(text, k, true); return; }
			}
			const epoch = ++this.epoch;
			this.abort();
			const ctrl = this.ctrl = new AbortController();
			this.hearing = text;
			this.redraw();
			const body = { text, addressed: !!(opts && opts.addressed), mode: this.mode(v), items: this.offered(v) };
			if (body.mode === "prompt") body.screen = this.h.screen(SCREEN_LINES);
			body.recent = this.session.recent();
			body.before = this.before();
			body.prefs = this.session.prefs.slice();
			const c = this.conv;
			if (this.answerShown()) body.answer = answerText(c.answer);
			else if (c && c.kind === "plan") {
				// The goal too, and a failed plan's why: "no, sector one" is a
				// change to it.
				body.plan = [c.goal ? "Goal: " + c.goal : "", c.steps || "",
					c.phase === "failed" && c.text ? "It failed: " + c.text : ""].filter(Boolean).join("\n");
			} else if (c && c.steps) body.plan = c.steps;
			dbg("hear request", { text, mode: body.mode, items: body.items.map((it) => it.id), screen: body.screen });
			hearRequest(body, ctrl.signal)
				.catch((err) => (err && err.name === "AbortError" ? null : { kind: "ignore", why: "couldn't reach the computer" }))
				.then((a) => {
					dbg("hear verdict", { text, verdict: a, stale: !a || epoch !== this.epoch });
					if (!a || epoch !== this.epoch) return; // stopped, or a newer utterance
					this.ctrl = null;
					this.hearing = "";
					this.act(text, a);
					this.redraw();
				});
		}

		act(text, a) {
			if (a.kind !== "ignore") this.unanswered = []; // used up: the order took them in
			this.session.add("Player said \u201C" + text + "\u201D: read as " + a.kind +
				(a.goal ? " (" + a.goal + ")" : "") + (a.kind === "ignore" && a.why ? " (" + a.why + ")" : ""));
			if (a.remember && this.session.addPref(a.remember)) {
				dbg("standing order", { text, remember: a.remember });
				this.fresh = a.remember; // goes with a change too: the draft hasn't heard it
				if (a.kind === "ignore") {
					this.unanswered = [];
					this.last = { note: "Standing order: " + a.remember, kind: "done" };
					return;
				}
			}
			switch (a.kind) {
			case "quick": return this.quick(text, a);
			// At the game's own prompt a plan comes with the keys that
			// back out of it first (assist-bridge-prompt.js).
			case "plan": return a.keys ? this.backout(text, a) : this.plan(text, "ask", a);
			case "change": return this.change(text, a);
			case "approve": return this.engage(text);
			case "question": return this.question(text, a);
			// Away from the game's own prompt the server let through only a
			// key that shows something (I, D, V): it goes at the command prompt.
			case "keys": return this.typed(text, a.keys, this.mode(this.h.view) !== "prompt");
			default: return this.ignore(text, a.why || "not for the computer");
			}
		}

		// feedback saves what the player said about Bridge, with the page's
		// state, through the Feedback box; nothing else happens.
		feedback(body) {
			dbg("feedback", { body });
			const ok = body && this.h.sendFeedback("[Bridge, spoken] " + body);
			this.last = ok ? { note: "Feedback noted: \u201C" + body + "\u201D", kind: "done" } :
				{ note: "Couldn't save that feedback", kind: "failed" };
			if (ok && window.TwBridgeTones) window.TwBridgeTones.play("heard");
			this.redraw();
		}

		// typed answers the game's own prompt with keys, and says what it
		// typed, so the player sees it understood.
		// any: the player named the key ("type B"), so it goes at the
		// command prompt too, not only at the game's own questions.
		typed(text, keys, any) {
			keys = String(keys || "");
			const mode = this.mode(this.h.view);
			if (!keys || (any ? mode === "running" : mode !== "prompt")) { this.ignore(text, "nothing to answer"); return; }
			dbg("typed", { text, keys });
			this.h.typeKeys(keys);
			const shown = keys.replace(/\r/g, "\u23CE");
			this.last = { note: "\u201C" + text + "\u201D \u2192 typed " + shown, kind: "done" };
			this.redraw();
		}

		// before is what was said in the last few seconds and ignored: a
		// fragment the next words may finish.
		before() {
			const since = Date.now() - BEFORE_MS;
			return (this.unanswered || []).filter((u) => u.at >= since).map((u) => u.text).join(" ");
		}

		ignore(text, why) {
			this.unanswered = (this.unanswered || []).filter((u) => u.at >= Date.now() - BEFORE_MS);
			this.unanswered.push({ text, at: Date.now() });
			dbg("ignored", { text, why });
			this.heard.push({ text, why });
			if (this.heard.length > KEEP_HEARD) this.heard.splice(0, this.heard.length - KEEP_HEARD);
			this.redraw();
		}

		// send runs a View item by ID, or says why it can't now.
		send(id, answers) {
			const v = this.h.view, it = find(v, id);
			if (!it || !usable(v, it)) return "can't do that from here";
			if (this.h.busy()) return "busy: say \u201Cstop\u201D first";
			dbg("run", { id, answers });
			this.h.run(it, answers);
			return "";
		}

		// base is what the View shows before an Input: its answer is
		// whatever comes after.
		base() {
			const v = this.h.view || {};
			return { base: JSON.stringify(v.report || null), baseNote: v.note || "" };
		}

		// start shows conv and sends its Input; conv goes on screen first,
		// since h.run draws at once. If the Input can't go, the screen
		// stays as it was and the words are shown as ignored.
		start(conv, id, answers, text) {
			const prev = this.conv;
			this.conv = conv;
			const why = this.send(id, answers);
			if (why) { this.conv = prev; this.ignore(text, why); }
		}

		quick(text, a) {
			const v = this.h.view, it = find(v, a.run);
			if (!it || !usable(v, it)) { this.ignore(text, "can't do that from here"); return; }
			const asks = asksOf(it);
			const answers = asks.map((_, i) => (Array.isArray(a.answers) && a.answers[i] != null ? String(a.answers[i]) : ""));
			if (a.confirm) {
				this.conv = { kind: "confirm", phase: "confirm", said: text, id: it.id, answers, line: a.confirm, label: it.label };
				return;
			}
			const conv = { kind: "quick", phase: "engaged", said: text, say: a.say || it.label, ...this.base() };
			this.launched(conv);
			this.start(conv, it.id, answers, text);
		}

		plan(text, id, a) {
			const goal = (a && a.goal) || text;
			// The same order again while its draft is on screen (or still
			// being written): keep that draft rather than write it anew.
			const c = this.conv;
			if (id === "ask" && c && c.kind === "plan" && (c.phase === "plan" || c.phase === "plotting") && sameGoal(c.goal, goal)) {
				dbg("same order: keep draft", { text });
				this.last = { note: "That plan is on screen: say \u201Cengage\u201D to run it.", kind: "" };
				this.redraw();
				return;
			}
			// A new goal over a draft on screen: Kelvin offers New script
			// only once the draft is gone, so discard it first.
			const v = this.h.view;
			const can = (view, x) => { const it = find(view, x); return !!(it && usable(view, it)); };
			if (id === "ask" && !can(v, "ask") && can(v, "draft:discard") && !this.h.busy()) {
				dbg("discard for new plan", { text });
				this.h.run(find(v, "draft:discard"), []);
				const epoch = this.epoch, until = Date.now() + 5000;
				const wait = () => {
					if (epoch !== this.epoch) return;
					const now = this.h.view;
					if (can(now, "ask") && !this.h.busy()) { this.conv = null; this.plan(text, id, a); return; }
					if (Date.now() < until) setTimeout(wait, 100);
					else this.ignore(text, "couldn't put the old plan away");
				};
				setTimeout(wait, 100);
				return;
			}
			const keep = id !== "ask" && this.conv && this.conv.kind === "plan" ? this.conv.steps : "";
			// The script writer hears the standing orders with every new
			// plan, and with a change that brought one.
			const fresh = this.fresh;
			this.fresh = "";
			const told = id === "ask" ? this.session.withPrefs(goal) :
				fresh ? goal + "\n\nStanding order from the player: " + fresh : goal;
			// A change keeps the goal it changes: saying that again is new.
			this.start({ kind: "plan", phase: "plotting", said: text, steps: keep, progress: (a && a.say) || "",
				goal: id === "ask" ? goal : (this.conv && this.conv.goal) || "", ...this.base() },
				id, answersFor(find(this.h.view, id) || {}, told), text);
		}

		// change: Change draft with the words; with no draft to change (the
		// plan failed before one was written) a new plan of the old goal
		// with the change in it, so "no, sector one" isn't a goal alone.
		change(text, a) {
			if (find(this.h.view, "draft:change")) { this.plan(text, "draft:change", a); return; }
			const c = this.conv;
			const what = (a && a.goal) || text;
			const goal = c && c.kind === "plan" && c.goal ? c.goal + " Change: " + what : what;
			this.plan(text, "ask", { ...a, goal });
		}

		// question goes to Bridge's answerer, which knows this session;
		// one about the game itself it hands back for Kelvin's answerer,
		// which knows the guides and the notebook.
		question(text) {
			const epoch = this.epoch;
			const conv = { kind: "question", phase: "asking", said: text, local: true, ...this.base() };
			this.conv = conv;
			this.redraw();
			const body = { question: text, log: this.session.all(), state: window.TwBridgeSession.state(this.h.view) };
			window.TwBridgeSession.ask(body)
				.catch(() => ({ defer: true }))
				.then((r) => {
					if (epoch !== this.epoch || this.conv !== conv) return; // stopped, or moved on
					dbg("answer", { text, reply: r });
					if (r && r.answer) {
						this.session.add("Computer answered: " + r.answer);
						Object.assign(conv, { phase: "answer", local: false, answer: { title: "Q: " + text, rows: [r.answer] } });
						this.redraw();
						return;
					}
					this.conv = null;
					this.start({ kind: "question", phase: "asking", said: text, ...this.base() },
						"question", answersFor(find(this.h.view, "question") || {}, text), text);
				});
		}

		// engage runs what waits for approval: the quick order on screen,
		// or the draft.
		engage(text) {
			this.session.add("Player approved (\u201C" + (text || "engage") + "\u201D)");
			dbg("engage", { text, conv: this.conv && { kind: this.conv.kind, phase: this.conv.phase } });
			const c = this.conv;
			if (!this.engageArmed()) { this.again(text || "engage"); return; }
			const was = { ...c };
			Object.assign(c, { phase: "engaged", error: "" }, this.base());
			this.launched(c);
			const why = c.kind === "confirm" ? this.send(c.id, c.answers) : this.send("draft:run", []);
			if (why) Object.assign(c, was, { error: why });
			this.redraw();
		}

		// again is "engage" with nothing waiting (an answer on screen, say):
		// the last plan again if its run stopped or failed and its draft is
		// still there to run; else there's nothing to approve.
		again(text) {
			const v = this.h.view, d = find(v, "draft:run");
			const ended = this.last && (this.last.kind === "failed" || this.last.kind === "stopped");
			if (!ended || !d || !usable(v, d) || this.h.busy()) { this.ignore(text, "nothing waiting to engage"); return; }
			dbg("engage: run the last plan again", { text, last: this.last });
			const conv = { kind: "plan", phase: "engaged", said: text, goal: this.lastGoal || "", ...this.base() };
			this.launched(conv);
			this.start(conv, "draft:run", [], text);
			this.redraw();
		}

		// stop: Kelvin's Stop while busy; otherwise belay what's on
		// screen (a plan is discarded). Nothing in flight can act after.
		stop() {
			this.session.add("Player said stop");
			dbg("stop", { conv: this.conv && this.conv.kind, running: !!(this.h.view && this.h.view.running) });
			this.epoch++;
			this.abort();
			this.hearing = "";
			const h = this.h, c = this.conv;
			if (h.busy()) {
				h.stop();
				if (c) c.stopping = true;
			} else if (c) {
				if (c.kind === "plan" && (c.phase === "plan" || c.phase === "failed")) {
					const d = find(h.view, "draft:discard");
					if (d && usable(h.view, d)) h.run(d, []);
				}
				this.conv = null;
				this.last = { note: "Belayed.", kind: "stopped" };
			}
			this.redraw();
		}

		// track follows the View: the plan or answer arriving, the run
		// starting and ending. Called on every render.
		track(v) {
			const c = this.conv;
			if (!c || !v) return;
			const r = JSON.stringify(v.report || null);
			const changed = r !== c.base;
			const failedNote = v.note_kind === "failed" && (v.note || "") !== c.baseNote;
			if (c.phase === "plotting") {
				const last = changed ? latestReply(v.report) : null;
				if (last && last.pending) c.progress = last.text || c.progress;
				else if (last && last.failed) Object.assign(c, { phase: "failed", text: last.text });
				else if (last) {
					Object.assign(c, { phase: "plan", steps: last.text || "" });
					const end = v.scene && (v.scene.beats || []).filter((b) => b.t === "end").pop();
					this.session.add("Plan drafted: " + (last.text || "") + (v.scene && v.scene.fails ? " This won't work: " + v.scene.fails : "") +
						(end ? " Predicted end: " + (end.label || end.kind || "") : "") +
						(v.scene && v.scene.unknown ? " Can't predict: " + v.scene.unknown : ""));
				}
				else if (failedNote) Object.assign(c, { phase: "failed", text: v.note });
			} else if (c.phase === "asking" && !c.local) {
				if (changed && v.report) Object.assign(c, { phase: "answer", answer: v.report });
				else if (failedNote) Object.assign(c, { phase: "failed", text: v.note });
			} else if (c.phase === "engaged" && v.running) {
				c.sawRun = true;
			} else if (c.phase === "engaged" && !this.underway()) {
				// The run is over (or never started): back to idle with how
				// it ended, or to the report a quick order brought.
				this.last = v.note ? { note: v.note, kind: v.note_kind || "" } : null;
				if (c.kind === "plan") this.lastGoal = c.goal || "";
				this.conv = changed && v.report && !v.report.chat ?
					{ kind: "question", phase: "answer", said: c.said, answer: v.report } : null;
			}
		}
	}

	Orders.plumbing = plumbing;
	window.TwBridgeOrders = Orders;
})();
