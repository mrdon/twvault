package assist

import (
	"fmt"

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
		return step{}, stopped("Stopped after " + plural(e.done, "sector") + ".")
	case e.done >= e.want:
		return step{}, done("Explored " + plural(e.done, "sector") + ".")
	}
	path := h.unexplored()
	if path == nil {
		return step{}, fail("Nothing unexplored within reach of the warps you know. Explored " + num(e.done) + ".")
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
	if !*plotted {
		*plotted = true
		return step{"plot", map[string]any{"to": to}}, end{}
	}
	return step{}, fail(fmt.Sprintf("No route to %d that avoids your hazards.", to))
}

// goTo flies to a sector a warp at a time (towards).
type goTo struct {
	running
	to      int
	plotted bool
}

func (e *goTo) label() string  { return fmt.Sprintf("Going to %d", e.to) }
func (*goTo) progress() string { return "" }

func (e *goTo) next(h *helper, d *events.Done) (step, end) {
	switch {
	case d != nil && !d.OK && d.Action == "plot":
		return step{}, fail(fmt.Sprintf("No route to %d known, and the computer found none.", e.to))
	case d != nil && !d.OK:
		return step{}, fail(failed(d))
	case h.w.Here == e.to:
		return step{}, done(fmt.Sprintf("Arrived at %d.", e.to))
	case e.stopped:
		return step{}, stopped(fmt.Sprintf("Stopped in %d.", h.w.Here))
	}
	return h.towards(e.to, &e.plotted)
}
