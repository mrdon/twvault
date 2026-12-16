package assist

import "github.com/mrdon/twvault/twmp/internal/assist/probeplan"

// The helper's own routes, over the warps the player knows, break ties
// between equally short routes as the game's course plotter does
// (probeplan.Courses, a port of 1.03d's PlotCourse). Where the helper's
// map holds the warps the game's course takes and no hazard is in the
// way, its route is then the course the game would fly, so path_to and
// the hops it shows match what the computer plots.
//
// The helper's own rules stay on top: it never enters a sector it keeps
// out of (unsafe: a hazard, others' mines or fighters, a suspect), not
// even to end there, where the game would end a course in a sector it
// avoids. Those sectors are cut from the graph (probeplan.Graph.Enter),
// so among the routes left the game's order still picks.

// routeGraph is the warps the player knows, entering only the sectors
// enter allows. It reaches only as far as the highest sector the map
// knows of, not the universe's size: a script may ask for routes in a
// loop, and sectors past the map have no route anyway.
func (h *helper) routeGraph(enter func(int) bool) probeplan.Graph {
	w := h.w
	n := w.MaxSector()
	for _, m := range []map[int][]int{w.Map, w.Links} {
		for s, ws := range m {
			n = max(n, s)
			for _, t := range ws {
				n = max(n, t)
			}
		}
	}
	warps := make([][]int, n+1)
	for s := 1; s <= n; s++ {
		warps[s] = w.Warps(s)
	}
	return probeplan.Graph{Warps: warps, Enter: enter}
}

// routes is the helper's routes from a sector over the warps it knows:
// hops to every sector reachable, and each one's previous sector, as
// the game would pick it. Sectors the helper keeps out of (unsafe) are
// never on a route.
func (h *helper) routes(from int) (hops, prev map[int]int) {
	if from == 0 {
		return nil, nil
	}
	t := probeplan.Courses(h.routeGraph(func(s int) bool { return !h.unsafe(s) }), from)
	hops, prev = map[int]int{from: 0}, map[int]int{}
	for s, n := range t.Hops {
		if n > 0 {
			hops[s], prev[s] = n, t.Parent[s]
		}
	}
	return hops, prev
}

func (h *helper) hopsFrom(from int) map[int]int {
	hops, _ := h.routes(from)
	return hops
}

// route is the known route from one sector to another, both included,
// or nil.
func (h *helper) route(from, to int) []int {
	if from == 0 || to == 0 {
		return nil
	}
	if from == to {
		return []int{from}
	}
	return probeplan.Courses(h.routeGraph(func(s int) bool { return !h.unsafe(s) }), from).Path(to)
}

// routeThrough is a route from one sector to another that may pass
// through suspected sectors pass allows, but never a hazard or a
// sector the game avoids; nil without one.
func (h *helper) routeThrough(from, to int, pass func(int) bool) []int {
	w := h.w
	enter := func(s int) bool {
		if !h.unsafe(s) {
			return true
		}
		_, sus := h.nb.Suspects[s]
		return sus && pass(s) && !h.hazard(s) && !w.Unsafe(s)
	}
	if from == 0 || to == from {
		return nil
	}
	return probeplan.Courses(h.routeGraph(enter), from).Path(to)
}
