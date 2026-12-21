// Bridge's memory of this session, for the computer's two readers: the
// classifier gets the last few lines (so "go anyway" means something),
// and the answerer gets them all (so "why didn't that work?" can be
// answered). Lines are plain words: what the player said and how it was
// read, plans drafted and their predicted end, how runs ended, refusals.
// It also keeps the player's standing orders for the session ("avoid
// sectors with ships"), as the classifier heard them: they go with every
// utterance to the classifier and with every plan's goal to the script
// writer. Lasting past the session is a later step (standing orders).
(function () {
	"use strict";

	const KEEP = 60;
	const RECENT = 12;
	const PREFS = 8; // the server's MaxPrefs
	// PREFS_CHARS caps the standing orders added to a plan's goal, so
	// the goal stays under the script menu's 2,000 characters.
	const PREFS_CHARS = 1200;
	const prefKey = (p) => String(p || "").toLowerCase().replace(/[^a-z0-9]+/g, " ").trim();
	// Notes that say only that something is under way: they'd crowd out
	// the lines that say how things went.
	const NOISE = /^(Writing a script|Asking|Thinking|Draft ready|Draft discarded|Answered)/;

	class Session {
		constructor() {
			this.lines = [];
			this.lastNote = "";
			this.prefs = [];
		}

		// addPref keeps a standing order, newest last, once each; true
		// when it is new.
		addPref(p) {
			p = String(p || "").replace(/\s+/g, " ").trim();
			if (!p || this.prefs.some((q) => prefKey(q) === prefKey(p))) return false;
			this.prefs.push(p);
			if (this.prefs.length > PREFS) this.prefs.splice(0, this.prefs.length - PREFS);
			this.add("Standing order: " + p);
			return true;
		}

		// withPrefs is a plan's goal with the standing orders after it,
		// for the script writer, who sees nothing else of the session.
		withPrefs(goal) {
			let tail = "";
			for (const p of this.prefs.slice().reverse()) {
				if (tail.length + p.length + 4 > PREFS_CHARS) break;
				tail = "\n- " + p + tail;
			}
			return tail ? goal + "\n\nStanding orders from the player for this session:" + tail : goal;
		}

		add(line) {
			line = String(line || "").replace(/\s+/g, " ").trim();
			if (!line) return;
			this.lines.push(line);
			if (this.lines.length > KEEP) this.lines.splice(0, this.lines.length - KEEP);
		}

		// sawView records how errands end, from each View's note.
		sawView(v) {
			const note = (v && v.note) || "";
			if (!note || note === this.lastNote) return;
			this.lastNote = note;
			if (NOISE.test(note)) return;
			this.add((v.note_kind === "failed" ? "Failed: " : "Result: ") + note);
		}

		recent() { return this.lines.slice(-RECENT); }
		all() { return this.lines.slice(); }

		// state is the ship now, in a line, for the answerer: all the View
		// knows of it (alignment and experience too), so "what's my
		// alignment?" is answered from it.
		static state(v) {
			if (!v) return "";
			const s = v.ship || {};
			const bits = [];
			const sector = s.sector || v.sector;
			if (sector) bits.push("sector " + sector);
			for (const k of ["turns", "credits", "holds", "holds_empty", "colonists", "fighters", "shields", "alignment", "experience", "ship_type"]) {
				if (s[k] !== undefined && s[k] !== null && s[k] !== "") bits.push(k.replace("_", " ") + " " + s[k]);
			}
			const c = s.cargo;
			if (c && typeof c === "object") {
				const held = Object.keys(c).filter((k) => c[k]).map((k) => c[k] + " " + k.replace("_", " "));
				if (held.length) bits.push("cargo " + held.join(", "));
			}
			if (v.running) bits.push("running: " + (v.running.label || v.running.name || "an errand"));
			return bits.join(", ");
		}
	}

	// ask sends a question to the answerer: {answer} or {defer: true}.
	function csrf() {
		const picks = document.getElementById("helper-picks");
		return (picks && picks.dataset.csrf) || "";
	}
	Session.ask = function (body, signal) {
		return fetch("/account/bridge/answer", {
			method: "POST", credentials: "same-origin", signal,
			headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf() },
			body: JSON.stringify(body),
		}).then((r) => (r.ok ? r.json() : { defer: true }));
	};

	window.TwBridgeSession = Session;
})();
