// Pure helpers for the replay viewer's clip range (replay.js). They take
// and return plain numbers, all ms on the game's clock, so they can be
// checked on their own: window.TwScrub in a browser console.
(function () {
	"use strict";

	const clamp = (v, lo, hi) => Math.max(lo, Math.min(hi, v));

	// moveEdge moves one edge ("start" or "end") of the clip r to t and
	// returns the new range. o holds min, max and def (the clip lengths)
	// and limit (the turn's length).
	//
	// Dragging (o.snap false) takes the other edge along only as far as
	// the min and max lengths need. Setting an edge where the player is
	// watching (I or O, o.snap true) is different: when the other edge is
	// behind it, or more than max away, it is a leftover from elsewhere in
	// the call, and keeping it would make a clip of the longest length the
	// player never chose; it moves to o.def away instead.
	function moveEdge(r, edge, t, o) {
		let { start, end } = r;
		if (edge === "start") {
			start = Math.round(clamp(t, 0, o.limit - o.min));
			if (o.snap && (end <= start || end - start > o.max)) end = Math.min(o.limit, start + o.def);
			end = clamp(end, start + o.min, start + o.max);
		} else {
			end = Math.round(clamp(t, o.min, o.limit));
			if (o.snap && (start >= end || end - start > o.max)) start = Math.max(0, end - o.def);
			start = clamp(start, end - o.max, end - o.min);
		}
		return { start, end };
	}

	// The scrub bar shows a view, {from, to}, of the call: all of it, or,
	// zoomed in, a window of span ms, so that in a long call the clip's
	// markers aren't a few pixels apart.

	// around is the window of span centred on t, kept inside the call.
	function around(t, span, duration) {
		if (span >= duration) return { from: 0, to: duration };
		const from = Math.round(clamp(t - span / 2, 0, duration - span));
		return { from, to: from + span };
	}

	// follow keeps t in view: when it leaves (playing on past the edge),
	// the window turns a page, putting t a quarter of the way in.
	function follow(v, t, duration) {
		if (t >= v.from && t <= v.to) return v;
		const span = v.to - v.from;
		return around(t + span / 4, span, duration);
	}

	// pct is where t falls on view v, in % of the bar; outside v it is
	// below 0 or above 100.
	const pct = (t, v) => (v.to > v.from ? (100 * (t - v.from)) / (v.to - v.from) : 0);

	window.TwScrub = { clamp, moveEdge, around, follow, pct };
})();
