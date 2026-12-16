package assist

import "time"

// When each sector was last displayed to the player: up close, by a
// holo scan or by a probe (the views sawShips keeps). A trader hunter
// wants the sectors it hasn't looked at for longest, since whoever
// parked there since is still unseen (probe_plan's "stale" weight).
// Fog of war: only displays the player was shown. Days, not instants:
// the game's day is the unit 1.03d plays in (turns renew daily).

// gameDay is a date as days since 1970-01-01: compact in the notebook.
func gameDay(t time.Time) int {
	y, m, d := t.Date()
	return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

// noteShown records that sector s was displayed today.
func (h *helper) noteShown(s int) {
	if s <= 0 || h.w.Date.IsZero() { // no game date seen yet: no day to record
		return
	}
	today := gameDay(h.w.Date)
	if h.nb.ShownDay == nil {
		h.nb.ShownDay = map[int]int{}
		// A notebook from before days were kept: what it saw is at
		// least this old, so its ages count from today.
		if h.nb.ShownSince == 0 {
			h.nb.ShownSince = today
		}
	}
	h.nb.ShownDay[s] = today
}

// shownAge is the days since s was last displayed, ok false if it
// never was (as far as the notebook knows). A sector seen before the
// notebook kept days is at least as old as the keeping.
func (h *helper) shownAge(s int) (int, bool) {
	today := gameDay(h.w.Date)
	if d, ok := h.nb.ShownDay[s]; ok {
		return max(today-d, 0), true
	}
	if !h.w.Seen(s) && h.w.Scanned[s] == nil {
		return 0, false
	}
	if h.nb.ShownSince == 0 {
		return 0, true
	}
	return max(today-h.nb.ShownSince, 0), true
}
