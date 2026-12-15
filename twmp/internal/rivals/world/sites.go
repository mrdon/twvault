package world

import "slices"

// Base sites for a planet, on the same map knowledge as hiding places
// (bubbles.go): a sector inside a believed bubble (one entrance to
// guard) or a corridor (two entrances of one sector each, which hunters
// probing every dead end look at less). A site is only believed until
// the course plotter confirms it (goals/hide.go backdoorTest, the one
// back-door test for parking and for planets).

// Site is a candidate base sector.
type Site struct {
	Sector    int
	Entrances []int // the sectors a guard would hold
	Bubble    bool  // inside a bubble (else a corridor)
	Belief    int   // 0-100: the bubble's (or corridor's) confidence
	FromSol   int   // hops from sector 1 over known warps (colonists come from Terra)
}

// BaseSites lists the sites the rival believes in, nearest to sector 1
// first: per bubble its deepest free sector, and every free corridor.
// Free: no port, no planet yet, not dangerous, no back door known, and
// not on a space lane (lanes.go), which every trader flies between Sol,
// the StarDock and the class 0 ports: a player found a rival's planet
// in one on their way and watched it (QA).
func (w *World) BaseSites() []Site {
	dist := w.hops(1)
	free := func(s int) bool {
		sec := w.Sectors[s]
		_, reach := dist[s]
		return reach && sec != nil && sec.Port == nil && len(sec.Planets) == 0 && !w.Unsafe(s) &&
			!w.FedSpace(s) && s != w.StarDock() && !w.Lane(s)
	}
	var out []Site
	for _, b := range w.Bubbles() {
		best, deep := 0, -1
		for _, s := range b.Sectors {
			if d := w.depth(b, s); free(s) && d > deep {
				best, deep = s, d
			}
		}
		if best != 0 {
			out = append(out, Site{Sector: best, Entrances: []int{b.Entrance}, Bubble: true,
				Belief: 10 * b.Confidence, FromSol: dist[best]})
		}
	}
	for _, s := range w.SectorIDs() {
		if !w.IsCorridor(s) || w.Backdoor[s] || !free(s) {
			continue
		}
		out = append(out, Site{Sector: s, Entrances: slices.Clone(w.Neighbours(s)),
			Belief: 10 * w.confidence(w.adj, []int{s}), FromSol: dist[s]})
	}
	slices.SortStableFunc(out, func(a, b Site) int { return a.FromSol - b.FromSol })
	return out
}

// hops is the distance in warps from a sector to each sector reachable
// over known warps.
func (w *World) hops(from int) map[int]int {
	dist := map[int]int{from: 0}
	queue := []int{from}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		ws := slices.Clone(w.warps(s))
		slices.Sort(ws)
		for _, n := range ws {
			if _, ok := dist[n]; !ok {
				dist[n] = dist[s] + 1
				queue = append(queue, n)
			}
		}
	}
	return dist
}

// SpotKey names a hiding place or base site for the back-door test:
// a bubble by its entrance, a corridor by itself, with the sectors to
// avoid when testing it. 0: neither, nothing to test.
func (w *World) SpotKey(spot int) (int, []int) {
	if b, ok := w.BubbleOf(spot); ok {
		return b.Entrance, []int{b.Entrance}
	}
	if w.IsCorridor(spot) {
		return spot, w.Neighbours(spot)
	}
	return 0, nil
}

// SpotConfirmed says whether the course plotter found no way into the
// spot but its entrances.
func (w *World) SpotConfirmed(spot int) bool {
	k, _ := w.SpotKey(spot)
	return k != 0 && w.Confirmed[k] && !w.Backdoor[k]
}
