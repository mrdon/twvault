package assist

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// Going somewhere far takes the game's course, not the helper's own
// route. The game's plotter knows every warp and the sectors the game
// avoids, and finds the shortest way; the helper's map knows only the
// warps the player has seen, so a route over it may be long, or there
// may be none at all to a sector the game can plot to at once. The
// computer plots at no turns (1.03d's C, F), so each errand asks it
// afresh for each destination: courses change as the player's avoid
// list does.
//
// The helper's own safety stays on top of the course:
//   - It flies the course a warp at a time, never by the autopilot.
//     Each warp is scanned ahead first (scan.go look), and mines or
//     fighters hitting the ship stop it at the next prompt (hurt); the
//     autopilot would fly on through both, and 1.03d doesn't always
//     avoid where mines destroyed the ship (QA: an escape pod's course
//     flew it back into them).
//   - A course through a sector the helper keeps out of is refused,
//     naming the sector: a hazard the game doesn't avoid, others' mines
//     or fighters seen there, or a sector a density scan doubts today.
//     It doesn't go round on its own map: the player decides, by
//     avoiding it in the game's computer (then the course goes round)
//     or by forgetting it. A suspect is the exception (roundSuspect):
//     players want trips to go round a likely ship, never stop.

// course is the game's last plotted course, from its first sector to
// its last; zero at the start of each errand.
type course struct {
	to   int
	path []int
}

// keepCourse keeps the course a plot showed.
func (h *helper) keepCourse(path []int) {
	if len(path) > 1 {
		h.course = course{to: path[len(path)-1], path: slices.Clone(path)}
	}
}

// courseTo is the rest of the course to a sector from where the ship
// is, here first; nil when the last course plotted doesn't pass here.
func (h *helper) courseTo(to int) []int {
	here := h.w.Here
	if h.course.to != to {
		return nil
	}
	if i := slices.Index(h.course.path, here); i >= 0 && i+1 < len(h.course.path) {
		return h.course.path[i:]
	}
	return nil
}

// towards is the next leg to a sector: one warp along the game's
// course, plotting it first (no turns), or why not. A sector next door
// needs no plot: the course would be that one warp (a sector the game
// avoids is a hazard, and refused). plotted is the errand's own flag:
// a plot made for the leg under way, so a course that still doesn't
// pass here ends the errand rather than plotting for ever.
func (h *helper) towards(to int, plotted *bool) (step, end) {
	return h.towardsThrough(to, plotted, nil)
}

// towardsThrough is towards that flies into and through the sectors
// only a density scan doubts that pass lets by (a script's move(n,
// through_suspects=...)), never a known hazard. nil lets none by.
func (h *helper) towardsThrough(to int, plotted *bool, pass func(int) bool) (step, end) {
	here := h.w.Here
	path := h.courseTo(to)
	if path == nil && slices.Contains(warpsOf(h.w, here), to) {
		path = []int{here, to}
	}
	if path == nil {
		if !*plotted {
			*plotted = true
			return step{"plot", map[string]any{"to": to}}, end{}
		}
		return step{}, fail(fmt.Sprintf("No course to %d from %d.", to, here)).because(events.ReasonNoRoute)
	}
	*plotted = false
	if s := h.offCourse(path[1:], h.scanner() == "holo", pass); s != 0 {
		if next := h.roundSuspect(to, s); next != 0 {
			return step{"move", map[string]any{"sector": next}}, end{}
		}
		if s == path[1] && h.suspected(s) && !h.hazard(s) && !h.w.Unsafe(s) {
			// Next door to a sector only a density scan doubts: holoFirst
			// turns this end into a holo scan of it (F16).
			h.wanted = s
		}
		return step{}, fail(h.notGoing(to, s)).because(ReasonHazard)
	}
	return step{"move", map[string]any{"sector": path[1]}}, end{}
}

// roundSuspect is the next warp of the helper's own known route to a sector
// that keeps out of every sector it would refuse, when the game's
// course runs through s, a sector only a density scan doubts (likely
// someone's ship): players want the trip to go round it, not stop
// (Bridge, 2026-12-21). 0 when s is the destination itself, a hazard
// or others' fighters or mines (the player decides those), or no known
// route goes round. The next leg plots again from where it lands.
func (h *helper) roundSuspect(to, s int) int {
	if s == to || !h.suspected(s) || h.hazard(s) || h.w.Unsafe(s) || h.unsafe(to) {
		return 0
	}
	if r := h.route(h.w.Here, to); len(r) > 1 {
		return r[1]
	}
	return 0
}

// ReasonHazard is why a move went nowhere, for a script: the course
// runs through a sector the helper keeps out of (no course at all is
// events.ReasonNoRoute).
const ReasonHazard = "hazard"

// offCourse is the first sector of a course the helper won't fly
// through, 0 for none. A suspect farther on is passed over with a holo
// scanner that hasn't looked at it yet: next door, a holo scan settles
// it (towards). pass lets suspects by (nil: none).
func (h *helper) offCourse(rest []int, holo bool, pass func(int) bool) int {
	for i, s := range rest {
		switch {
		case h.hazard(s) || h.w.Unsafe(s):
			return s
		case (pass == nil || !pass(s)) && h.suspected(s) && (i == 0 || !holo || h.nb.Suspects[s].Holo):
			return s
		}
	}
	return 0
}

// hardHazard is the first sector of a course that is a hazard or holds
// others' mines or fighters, ignoring today's suspects; 0 for none.
// Smart move flies up to a suspect and stops there.
func (h *helper) hardHazard(rest []int) int {
	for _, s := range rest {
		if h.hazard(s) || h.w.Unsafe(s) {
			return s
		}
	}
	return 0
}

// notGoing says why the helper won't fly to a sector: s, on the way or
// the sector itself, is one it keeps out of. What a scan said of s is in
// the note now, so it isn't said again after it.
func (h *helper) notGoing(to, s int) string {
	h.told = slices.DeleteFunc(h.told, func(t string) bool {
		return strings.HasPrefix(t, fmt.Sprintf("Skipped %d:", s))
	})
	if s == to {
		return fmt.Sprintf("Not going to %d: %s.", to, h.keepsOut(s))
	}
	return fmt.Sprintf("Not going to %d: the game's course runs through %d (%s).", to, s, h.keepsOut(s))
}

// keepsOut says, in a few words, why the helper keeps out of a sector.
func (h *helper) keepsOut(s int) string {
	z, hurt := h.nb.Hazards[s]
	q, sus := h.nb.Suspects[s]
	switch {
	case hurt && z.Why == destroyed:
		return "your ship was destroyed there"
	case hurt && z.Why != avoided:
		return "hit by " + hazardWhy(z.Why) + " there"
	case h.w.Avoids[s] || hurt:
		return "avoided"
	case sus && q.Holo:
		return "holo scan: " + q.Why
	case h.w.Unsafe(s):
		return "others' mines or fighters seen there"
	case q.Why != "":
		return "density scan: " + q.Why
	}
	return fmt.Sprintf("density %s, %s expected", num(q.Density), num(q.Expected))
}
