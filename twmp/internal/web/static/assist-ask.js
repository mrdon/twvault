// The built-in helper's questions (an item's asks): their choices and
// labels, and the shared one-question-at-a-time typing every layout
// uses (h.askKey, assist.js). Split from assist.js, the controller, as
// window.TwHelperAsk; loaded before it.
(function () {
	"use strict";

	const ESC = "\x1b";

	// asksOf is an item's questions in order; the older View had one Ask.
	function asksOf(it) {
		if (Array.isArray(it.asks)) return it.asks;
		return it.ask ? [it.ask] : [];
	}

	// choicesOf is a question's choices as {c, label}: the choice sent
	// back, and what to show for it (Ask.labels, when the core gives
	// them: a planet pick's keys read as "Home #12 (sector 4...)").
	function choicesOf(q) {
		const cs = q && Array.isArray(q.choices) ? q.choices : [];
		const ls = q && Array.isArray(q.labels) && q.labels.length === cs.length ? q.labels : cs;
		return cs.map((c, i) => ({ c, label: String(ls[i]) }));
	}

	// labelOf is what to show for an answer or default: its label.
	function labelOf(q, v) {
		const m = choicesOf(q).find((x) => x.c === v);
		return m ? m.label : v;
	}

	// longChoices: too many to number one key each (or only the nearest
	// of many, Ask.search): typing filters them instead.
	function longChoices(q) {
		return !!(q && (q.search || choicesOf(q).length > 9));
	}

	// matching is the choices whose label or choice holds text.
	function matching(q, text) {
		const t = (text || "").toLowerCase();
		return choicesOf(q).filter((x) => !t || x.label.toLowerCase().includes(t) || x.c.toLowerCase().includes(t));
	}

	// endsOn says whether answer ends the questions (Ask.ends: "No" to
	// "Go blind?" asks no more; the item runs with the answers so far).
	// "" is the question's default.
	function endsOn(q, answer) {
		const a = answer === "" ? ((q && q.default) || "") : answer;
		return !!(q && Array.isArray(q.ends) && q.ends.includes(a));
	}

	// key is the shared typing of h.asking's questions, one at a
	// time: Enter takes what is typed (or the default) and goes on,
	// Esc backs out with nothing sent, Backspace on an empty answer
	// goes back a question. A question with choices takes a choice's
	// number at once.
	function key(h, data) {
		const a = h.asking;
		if (!a) return false;
		const q = a.asks[a.i];
		const choices = Array.isArray(q.choices) ? q.choices : [];
		const next = (answer) => {
			a.answers[a.i] = answer;
			a.answer = "";
			a.sel = 0;
			a.moved = false;
			const stop = endsOn(a.asks[a.i], answer);
			a.i++;
			if (stop || a.i >= a.asks.length) h.run(a.item, a.answers.slice(0, a.i));
			else h.render();
		};
		if (data === ESC) { h.cancel(); return true; }
		if (longChoices(q)) return findKey(h, a, q, data, next);
		if (data === "\r") { next(a.answer); return true; }
		if (data === "\x7f" || data === "\b") {
			if (a.answer) a.answer = a.answer.slice(0, -1);
			else if (a.i > 0) { a.i--; a.answer = a.answers[a.i] || ""; }
			h.render();
			return true;
		}
		if (choices.length) {
			const n = Number(data);
			if (Number.isInteger(n) && n >= 1 && n <= choices.length) next(choices[n - 1]);
			return true;
		}
		if (/^[\x20-\x7e]+$/.test(data)) {
			a.answer = (a.answer + data).slice(0, 12);
			h.render();
		}
		return true;
	}

	// findKey types a long list's question: what is typed filters the
	// choices (the first 9 shown), arrows move the pick among them,
	// Enter takes it: the default with nothing typed or moved, or the
	// typed text itself where the core searches (Ask.search).
	function findKey(h, a, q, data, next) {
		const shown = matching(q, a.answer).slice(0, 9);
		const sel = Math.min(a.sel || 0, Math.max(shown.length - 1, 0));
		if (data === "\x1b[A" || data === "\x1b[B") {
			a.sel = Math.max(0, Math.min(shown.length - 1, sel + (data === "\x1b[A" ? -1 : 1)));
			a.moved = true;
		} else if (data === "\r") {
			if (!a.answer && !a.moved) next("");
			else if (shown.length) next(shown[sel].c);
			else if (q.search) next(a.answer);
			return true;
		} else if (data === "\x7f" || data === "\b") {
			if (a.answer) a.answer = a.answer.slice(0, -1);
			else if (a.i > 0) { a.i--; a.answer = ""; }
			a.sel = 0;
		} else if (/^[\x20-\x7e]+$/.test(data)) {
			a.answer = (a.answer + data).slice(0, 24);
			a.sel = 0;
		}
		h.render();
		return true;
	}


	window.TwHelperAsk = { asksOf, choicesOf, labelOf, longChoices, matching, endsOn, key };
})();
