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

	window.TwScrub = { clamp, moveEdge };
})();
