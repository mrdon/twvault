package assist

import (
	"fmt"

	"github.com/mrdon/twvault/internal/events"
)

// The turn reserve (F8): an errand stops before an action that would
// take the turns left below what the player keeps. The game says
// nothing of an action's cost before it is made, so the helper learns
// it from the turns the status showed before and after.

// sent is the action under way, as it was sent.
type sent struct {
	action string
	hops   int // a move's hops by the known route; 0 when none was known
	to     int // a move's sector
	turns  int // turns left when sent, -1 if unknown
}

// defaultPath is the hops guessed for a move with no known route
// before any course was seen.
const defaultPath = 10

// learnCost keeps what the action under way cost, from the status the
// game showed before its done.
func (h *helper) learnCost(d *events.Done) {
	s, now := h.sent, h.w.Turns()
	if !d.OK || s.turns < 0 || now < 0 || s.action != d.Action {
		return
	}
	drop := s.turns - now
	if drop <= 0 {
		return
	}
	switch d.Action {
	case "move":
		if s.hops == 1 {
			h.nb.PerWarp = drop
		}
	case "trade", "land":
		if h.nb.Cost == nil {
			h.nb.Cost = map[string]int{}
		}
		h.nb.Cost[d.Action] = max(h.nb.Cost[d.Action], drop)
	}
}

// hops is a move's known hops, 0 for anything else or with no route.
func (h *helper) hops(s step) int {
	if s.action != "move" {
		return 0
	}
	to, _ := s.args["sector"].(int)
	if r := h.route(h.w.Here, to); r != nil {
		return len(r) - 1
	}
	return 0
}

// cost is the turns an action is expected to take.
func (h *helper) cost(s step) int {
	switch s.action {
	case "move":
		n := h.hops(s)
		if n == 0 {
			n = cmpOr(h.nb.MaxPath, defaultPath)
		}
		return n * cmpOr(h.nb.PerWarp, 1)
	case "trade", "land":
		return cmpOr(h.nb.Cost[s.action], 1)
	case "scan":
		// 1.03d deducts a turn for a holo scan ("One turn deducted"),
		// none for a density scan (TW2002.OVR's strings; F16).
		if s.args["kind"] == "holo" {
			return 1
		}
	}
	return 0
}

// reserved is why the errand ends before s, or "". Only actions that
// start at the command prompt are held back, so an errand stopped by
// its reserve leaves the player there, never on a planet.
func (h *helper) reserved(s step) end {
	keep, left := h.errand.reserve(), h.w.Turns()
	if !atCommand(s.action) || s.action == "plot" {
		return end{}
	}
	if keep <= 0 || left < 0 || left-h.cost(s) >= keep {
		return end{}
	}
	return h.keeping()
}

// keeping ends the errand at its reserve.
func (h *helper) keeping() end {
	keep, left := h.errand.reserve(), h.w.Turns()
	if h.steps == 0 {
		// Nothing done at all: the player needs to see why.
		return fail(fmt.Sprintf("Keep %s turns; %s left.", num(keep), num(left)))
	}
	// The player's own limit, after some of the errand: it did what
	// was asked of it.
	return done(fmt.Sprintf("Stopped: keep %s turns, %s left.", num(keep), num(left)) + h.errand.summary())
}

// short says whether the turns left, less need, dip below the reserve.
func (h *helper) short(need int) bool {
	keep, left := h.errand.reserve(), h.w.Turns()
	return keep > 0 && left >= 0 && left-need < keep
}

// atCommand says whether an action starts at the command prompt: an
// errand may end before one and leave the player there.
func atCommand(action string) bool {
	switch action {
	case "move", "trade", "land", "plot", "scan", "buy", "probe":
		return true
	}
	return false
}

func cmpOr(n, def int) int {
	if n > 0 {
		return n
	}
	return def
}
