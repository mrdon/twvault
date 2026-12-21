// Bridge's memory of this session, for the computer's two readers: the
// classifier gets the last few lines (so "go anyway" means something),
// and the answerer gets them all (so "why didn't that work?" can be
// answered). Lines are plain words: what the player said and how it was
// read, plans drafted and their predicted end, how runs ended, refusals.
(function () {
	"use strict";

	const KEEP = 60;
	const RECENT = 12;
	// Notes that say only that something is under way: they'd crowd out
	// the lines that say how things went.
	const NOISE = /^(Writing a script|Asking|Thinking|Draft ready|Draft discarded|Answered)/;

	class Session {
		constructor() {
			this.lines = [];
			this.lastNote = "";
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

		// state is the ship now, in a line, for the answerer.
		static state(v) {
			if (!v) return "";
			const s = v.ship || {};
			const bits = [];
			const sector = s.sector || v.sector;
			if (sector) bits.push("sector " + sector);
			for (const k of ["turns", "credits", "holds", "free", "fighters", "shields", "ship_type"]) {
				if (s[k] !== undefined && s[k] !== null && s[k] !== "") bits.push(k.replace("_", " ") + " " + s[k]);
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
