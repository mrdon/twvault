package world

import "slices"

// Bubbles: small regions of sectors reached through one entrance
// sector (the gate): the only connection between the region and the
// rest of the universe, counting warps both ways, one-way ones
// included. A bubble is the natural place to park, guard and hide (one
// way in) and is never a lane; it is also where a hunter who knows the
// map looks first. Some players prefer a corridor: a sector with two
// entrances, each one sector, less obvious than a dead end and still
// guardable at two choke points.
//
// Only warps known for certain count, and every sector of a bubble
// must have its warps out fully known (displayed, or in the game's warp
// map): a sector whose warps are unknown, or a member warping into one,
// is unknown ground, never closed (Bridge, 2026-12-21: a script took a
// sector ringed by unexplored ones for a bubble and launched Genesis
// there). The warps out of sectors not fully known are unknown, so a one-way warp into a bubble from a
// sector it never saw (a back door) can't be ruled out: a bubble is
// believed, with Confidence the share of the sectors around it whose
// warps are known. A bubble where someone got at the rival's parked
// ship is marked a back door and not trusted again.

// maxBubble is the most sectors a bubble may hold: bigger regions are
// just the rest of the universe on the far side of a choke point.
const maxBubble = 8

// Bubble is a believed bubble: its entrance and sectors (in order).
type Bubble struct {
	Entrance   int
	Sectors    []int
	Confidence int // 0-10
}

// adjacency is every known warp, both ways: a warp from a to b means b
// is reachable from a and a is a way out of b.
func (w *World) adjacency() map[int][]int {
	adj := map[int][]int{}
	add := func(a, b int) {
		if !slices.Contains(adj[a], b) {
			adj[a] = append(adj[a], b)
		}
	}
	for _, s := range w.SectorIDs() {
		for _, n := range w.warps(s) {
			add(s, n)
			add(n, s)
		}
	}
	for _, s := range sortedKeys(w.Map) {
		for _, n := range w.Map[s] {
			add(s, n)
			add(n, s)
		}
	}
	for _, s := range sortedKeys(w.Links) {
		for _, n := range w.Links[s] {
			add(s, n)
			add(n, s)
		}
	}
	for s := range adj {
		slices.Sort(adj[s])
	}
	return adj
}

// Bubbles lists the bubbles the rival believes in, by entrance then
// first sector. Cached until more sectors are seen.
func (w *World) Bubbles() []Bubble {
	if w.bubbles != nil && w.bubblesAt == len(w.Sectors)+len(w.Links)+len(w.Map) {
		return w.bubbles
	}
	adj := w.adjacency()
	w.adj = adj
	var out []Bubble
	seen := map[int]bool{} // sectors already in a bubble
	for _, e := range w.SectorIDs() {
		if w.FedSpace(e) {
			continue
		}
		for _, n := range adj[e] {
			if seen[n] || w.FedSpace(n) {
				continue
			}
			region, closed := w.region(adj, n, e)
			if !closed || len(region) == 0 {
				continue
			}
			b := Bubble{Entrance: e, Sectors: region, Confidence: w.confidence(adj, region)}
			if w.Backdoor[e] {
				continue
			}
			for _, s := range region {
				seen[s] = true
			}
			out = append(out, b)
		}
	}
	w.bubbles, w.bubblesAt = out, len(w.Sectors)+len(w.Links)+len(w.Map)
	return out
}

// region is the sectors reachable from start without passing gate, if
// they close off within maxBubble, every one with all its warps out
// known (a sector with unknown warps leaves the region open), none
// FedSpace, a lane, a port of class 0 or the StarDock.
func (w *World) region(adj map[int][]int, start, gate int) ([]int, bool) {
	in := map[int]bool{start: true}
	queue := []int{start}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		if w.WarpsKnown(s) != WarpsAll || w.FedSpace(s) || w.Lane(s) || s == w.StarDock() {
			return nil, false
		}
		for _, n := range adj[s] {
			if n == gate || in[n] {
				continue
			}
			if len(in) >= maxBubble {
				return nil, false
			}
			in[n] = true
			queue = append(queue, n)
		}
	}
	return sortedKeys(in), true
}

// confidence is the share, in tenths, of the sectors up to three
// warps around the region whose warps are known: an unseen one may
// hide a one-way warp in.
func (w *World) confidence(adj map[int][]int, region []int) int {
	depth := map[int]int{}
	queue := []int{}
	for _, s := range region {
		depth[s] = 0
		queue = append(queue, s)
	}
	known, around := 0, 0
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		if depth[s] > 0 {
			around++
			if w.WarpsKnown(s) == WarpsAll {
				known++
			}
		}
		if depth[s] == 3 {
			continue
		}
		for _, n := range adj[s] {
			if _, ok := depth[n]; !ok {
				depth[n] = depth[s] + 1
				queue = append(queue, n)
			}
		}
	}
	if around == 0 {
		return 10
	}
	return known * 10 / around
}

// BubbleOf returns the bubble a sector lies in, ok false if none.
func (w *World) BubbleOf(s int) (Bubble, bool) {
	for _, b := range w.Bubbles() {
		if slices.Contains(b.Sectors, s) {
			return b, true
		}
	}
	return Bubble{}, false
}

// IsCorridor says whether a sector is a two-entrance spot: seen, with
// exactly two neighbours by known warps, both seen; off the lanes and
// out of FedSpace.
func (w *World) IsCorridor(s int) bool {
	if !w.Seen(s) || w.FedSpace(s) || w.Lane(s) {
		return false
	}
	w.Bubbles() // fills the cached adjacency
	ns := w.adj[s]
	return len(ns) == 2 && w.Seen(ns[0]) && w.Seen(ns[1])
}

// MarkBackdoor stops trusting the bubble holding s: someone reached a
// ship parked inside it.
func (w *World) MarkBackdoor(s int) {
	b, ok := w.BubbleOf(s)
	if !ok {
		return
	}
	if w.Backdoor == nil {
		w.Backdoor = map[int]bool{}
	}
	w.Backdoor[b.Entrance] = true
	w.bubbles = nil
}

// BubbleSectors is every sector of a believed bubble, in order: where
// a hunter who knows the map looks for hidden ships.
func (w *World) BubbleSectors() []int {
	var out []int
	for _, b := range w.Bubbles() {
		out = append(out, b.Sectors...)
	}
	slices.Sort(out)
	return out
}

// Neighbours is a sector's neighbours by known warps, both ways.
func (w *World) Neighbours(s int) []int {
	w.Bubbles()
	return w.adj[s]
}

// Forget drops the cached bubbles, after a back door is found.
func (w *World) Forget() { w.bubbles = nil }
