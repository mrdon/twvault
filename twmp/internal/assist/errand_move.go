package assist

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// explore goes to the nearest sector not yet visited, over the warps
// known, again and again: nearest, not most promising, which would be
// the helper choosing for the player.
// It moves one warp at a time along its own route, never the
// autopilot's: the route keeps out of sectors where the ship was hurt,
// which the game's course plotter knows nothing of.
type explore struct {
	running
	want, done int
	fresh      bool // the move under way enters a sector not yet seen
	blind      bool // the player said to go on with no scanner
}

func (e *explore) label() string    { return "Exploring" }
func (e *explore) progress() string { return fmt.Sprintf("%d of %d sectors", e.done, e.want) }
func (e *explore) summary() string  { return " Explored " + num(e.done) + "." }

func (e *explore) next(h *helper, d *events.Done) (step, end) {
	if d != nil {
		if !d.OK {
			return step{}, fail(failed(d))
		}
		if e.fresh {
			e.done++
		}
	}
	switch {
	case e.stopped:
		return step{}, stopped("Stopped after " + plural(e.done, "sector") + h.skips() + ".")
	case e.done >= e.want:
		return step{}, done("Explored " + plural(e.done, "sector") + h.skips() + ".")
	}
	path := h.unexplored()
	if path == nil {
		return step{}, fail("Nothing unexplored in reach. Explored " + num(e.done) + h.skips() + ".")
	}
	e.fresh = len(path) == 1
	return step{"move", map[string]any{"sector": path[0]}}, end{}
}

// unexplored is the path (here excluded) to the nearest sector not yet
// visited, by hops then sector number, over safe sectors only.
func (h *helper) unexplored() []int {
	w := h.w
	hops, _ := h.routes(w.Here)
	best := 0
	for s, n := range hops {
		if n > 0 && !w.Seen(s) && (best == 0 || n < hops[best] || n == hops[best] && s < best) {
			best = s
		}
	}
	if best == 0 {
		return nil
	}
	r := h.route(w.Here, best)
	return r[1:]
}

// towards is the next leg to a sector: one warp along the helper's
// own hazard-free route. The game's autopilot is never given a far
// sector: its course knows only the game's avoid list, and the game
// doesn't add a sector where mines destroyed the ship to it (QA: an
// autopilot course through such a sector flew the pod into its mines).
// With no route known it has the computer plot one first (no turns),
// whose course teaches the warps; still none around the hazards, it
// refuses. plotted is the errand's own flag for that plot.
func (h *helper) towards(to int, plotted *bool) (step, end) {
	if r := h.route(h.w.Here, to); len(r) > 1 {
		return step{"move", map[string]any{"sector": r[1]}}, end{}
	}
	if r := h.viaSuspect(h.w.Here, to); len(r) > 1 {
		if h.suspected(r[1]) {
			// Next door to the suspect the way needs: fail, and holoFirst
			// turns that into a holo scan of it (F16).
			h.wanted = r[1]
			h.said(h.skipped(r[1]))
			return step{}, fail(fmt.Sprintf("No safe route to %d.", to))
		}
		return step{"move", map[string]any{"sector": r[1]}}, end{}
	}
	if !*plotted {
		*plotted = true
		return step{"plot", map[string]any{"to": to}}, end{}
	}
	if h.suspected(to) && h.holoAt != h.w.Here { // a holo scan said it already
		// Where it is going is what a scan made it doubt: say so, and
		// let a holo scan settle it when it is next door (holoFirst).
		if slices.Contains(h.w.Warps(h.w.Here), to) {
			h.wanted = to
		}
		h.said(h.skipped(to))
	}
	return step{}, fail(fmt.Sprintf("No safe route to %d.", to))
}

// goTo flies to a sector a warp at a time (towards). Careful (Smart
// move) stops instead of going around when the density scan before a
// warp makes the next sector suspect, so the player decides.
type goTo struct {
	running
	to      int
	plotted bool
	moved   bool // a warp was made
	careful bool
	planned int // careful: the warp the scan under way came before
}

func (e *goTo) label() string {
	if e.careful {
		return fmt.Sprintf("Smart move to %d", e.to)
	}
	return fmt.Sprintf("Going to %d", e.to)
}
func (*goTo) progress() string { return "" }

func (e *goTo) next(h *helper, d *events.Done) (step, end) {
	if e.careful && d == nil && e.planned != 0 {
		// Asked again after the scan: the planned warp is still to make.
		switch {
		case h.noScanner:
			return step{}, fail(fmt.Sprintf("Stopped in %d: no scanner to look ahead.", h.w.Here))
		case h.suspected(e.planned):
			// Said here, not as a skip: it didn't go round.
			h.told = slices.DeleteFunc(h.told, func(t string) bool {
				return strings.HasPrefix(t, fmt.Sprintf("Skipped %d:", e.planned))
			})
			return step{}, stopped(fmt.Sprintf("Stopped in %d: %s", h.w.Here, odd(h, e.planned)))
		}
	}
	if e.careful && (d == nil || d.OK) && h.w.Here != e.to && !e.stopped {
		// Straight on, through suspects too: Smart move stops at one
		// rather than going round (towards would detour silently).
		if r := h.routeThrough(h.w.Here, e.to, func(suspect) bool { return true }); len(r) > 1 {
			if h.suspected(r[1]) {
				return step{}, stopped(fmt.Sprintf("Stopped in %d: %s", h.w.Here, odd(h, r[1])))
			}
			e.planned = r[1]
			return step{"move", map[string]any{"sector": r[1]}}, end{}
		}
	}
	s, end := e.leg(h, d)
	e.planned = 0
	if s.action == "move" {
		e.moved = true
		e.planned, _ = s.args["sector"].(int)
	}
	return s, end
}

// odd says what about a suspected sector's density stopped Smart move.
func odd(h *helper, s int) string {
	z := h.nb.Suspects[s]
	if z.Why != "" {
		return fmt.Sprintf("%d shows %s.", s, z.Why)
	}
	return fmt.Sprintf("%d has density %s, %s expected.", s, num(z.Density), num(z.Expected))
}

func (e *goTo) leg(h *helper, d *events.Done) (step, end) {
	switch {
	case d != nil && !d.OK && d.Action == "plot":
		return step{}, fail(fmt.Sprintf("No route to %d.", e.to))
	case d != nil && !d.OK:
		return step{}, fail(failed(d))
	case h.w.Here == e.to:
		return step{}, done(fmt.Sprintf("Arrived at %d.", e.to))
	case e.stopped:
		return step{}, stopped(fmt.Sprintf("Stopped in %d.", h.w.Here))
	}
	return h.towards(e.to, &e.plotted)
}

// viaSuspect is a route to a sector through sectors only a density
// scan doubts, for a ship with a holo scanner, which can settle each
// from next door (F16: a suspected destination, or the only way
// through, is holo-scanned, not refused from afar). The suspects it
// can't settle (one already holo-scanned from here) stay closed; nil
// without a holo scanner or a way.
func (h *helper) viaSuspect(from, to int) []int {
	if h.scanner() != "holo" {
		return nil
	}
	return h.routeThrough(from, to, func(z suspect) bool { return !z.Holo })
}

// routeThrough is a route from one sector to another that may pass
// through suspected sectors pass allows, but never a hazard or a
// sector the game avoids; nil without one.
func (h *helper) routeThrough(from, to int, pass func(suspect) bool) []int {
	w := h.w
	ok := func(s int) bool {
		if !h.unsafe(s) {
			return true
		}
		z, sus := h.nb.Suspects[s]
		return sus && pass(z) && !h.hazard(s) && !w.Unsafe(s)
	}
	prev := map[int]int{from: 0}
	queue := []int{from}
	for len(queue) > 0 && prev[to] == 0 {
		s := queue[0]
		queue = queue[1:]
		for _, n := range warpsOf(w, s) {
			if _, seen := prev[n]; !seen && n != from && ok(n) {
				prev[n] = s
				queue = append(queue, n)
			}
		}
	}
	if _, found := prev[to]; !found || to == from {
		return nil
	}
	path := []int{to}
	for s := to; s != from; {
		s = prev[s]
		path = append([]int{s}, path...)
	}
	return path
}

// skips counts the suspects the errand skipped, for Explore's note:
// ", skipped 2 suspect"; "" if none.
func (h *helper) skips() string {
	n := 0
	for _, t := range h.told {
		if strings.HasPrefix(t, "Skipped ") {
			n++
		}
	}
	if n == 0 {
		return ""
	}
	return fmt.Sprintf(", skipped %d suspect", n)
}
