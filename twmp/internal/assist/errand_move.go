package assist

import (
	"fmt"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// explore goes to the nearest sector not yet visited, over the warps
// known, again and again: nearest, not most promising, which would be
// the helper choosing for the player.
// It moves one warp at a time along its own route over known warps:
// the nearest sector not yet seen is the helper's question, not one the
// game's course plotter can answer.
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

// goTo flies to a sector a warp at a time along the game's course
// (towards).
type goTo struct {
	running
	to      int
	plotted bool
	moved   bool // a warp was made
}

func (e *goTo) label() string  { return fmt.Sprintf("Going to %d", e.to) }
func (*goTo) progress() string { return "" }

func (e *goTo) next(h *helper, d *events.Done) (step, end) {
	s, end := e.leg(h, d)
	if s.action == "move" {
		e.moved = true
	}
	return s, end
}

// odd says what about a suspected sector's density is unexplained
// (a script's sector(n).suspect; Smart move stops on it).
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
		return step{}, fail(fmt.Sprintf("No course to %d: %s.", e.to, words(d)))
	case d != nil && !d.OK:
		return step{}, fail(failed(d))
	case h.w.Here == e.to:
		return step{}, done(fmt.Sprintf("Arrived at %d.", e.to))
	case e.stopped:
		return step{}, stopped(fmt.Sprintf("Stopped in %d.", h.w.Here))
	}
	return h.towards(e.to, &e.plotted)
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
