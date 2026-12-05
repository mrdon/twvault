package world

import (
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"slices"
	"strings"
)

// Exploring picks where to look next. A sector not yet visited is worth
// more the more it promises: a port that would make a pair with a known
// neighbour's port most, any port next, a sector nothing is known of
// next, and a sector seen from afar to be empty least (it still shows
// its warps). Distance counts against it.

// ExploreTarget is the most promising sector not yet visited and the
// path to it over known warps; nil if none can be reached.
func (w *World) ExploreTarget() []int {
	here := w.Here
	nbrs := w.neighbours()
	prev := map[int]int{here: here}
	dist := map[int]int{here: 0}
	queue := []int{here}
	best, bestScore := 0, 0
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		if s != here && !w.Seen(s) {
			if sc := w.worth(s, nbrs)*knobs.K.WorthMult - dist[s]*knobs.K.WorthStep; best == 0 || sc > bestScore {
				best, bestScore = s, sc
			}
			continue // the warps out of an unvisited sector are unknown, or a probe's guess
		}
		ws := slices.Clone(w.warps(s))
		slices.Sort(ws)
		for _, n := range ws {
			if _, ok := prev[n]; !ok && !w.Unsafe(n) {
				prev[n], dist[n] = s, dist[s]+1
				queue = append(queue, n)
			}
		}
	}
	if best == 0 {
		return nil
	}
	var p []int
	for s := best; s != here; s = prev[s] {
		p = append([]int{s}, p...)
	}
	return p
}

// worth is what visiting s promises.
func (w *World) worth(s int, nbrs map[int][]int) int {
	v := w.Scanned[s]
	switch {
	case v == nil:
		return knobs.K.WorthUnknown
	case v.Port == nil || len(v.Port.Trade) != 3:
		return knobs.K.WorthEmpty
	}
	for _, n := range nbrs[s] {
		if p := w.Ports[n]; p != nil && !w.Unsafe(n) && Complement(p.Trade, v.Port.Trade) {
			return knobs.K.WorthPair
		}
	}
	return knobs.K.WorthPort
}

// neighbours is, for each sector, the sectors known to warp to it or
// from it.
func (w *World) neighbours() map[int][]int {
	out := map[int][]int{}
	add := func(a, b int) {
		if !slices.Contains(out[a], b) {
			out[a] = append(out[a], b)
		}
	}
	for _, id := range w.SectorIDs() {
		for _, n := range w.Sectors[id].Warps {
			add(n, id)
			add(id, n)
		}
	}
	for _, from := range sortedKeys(w.Links) {
		for _, to := range w.Links[from] {
			add(to, from)
			add(from, to)
		}
	}
	return out
}

// Complement says whether two ports' trades ("BBS") make a pair: one
// sells a product the other buys.
func Complement(a, b string) bool {
	if len(a) != 3 || len(b) != 3 {
		return false
	}
	for i := range 3 {
		if a[i] != b[i] && strings.ContainsRune("BS", rune(a[i])) && strings.ContainsRune("BS", rune(b[i])) {
			return true
		}
	}
	return false
}

// ProbeTarget is a sector worth sending a probe to, by pick (a random
// number from the caller's seeded source): one nothing is known of,
// so its way there crosses unknown space. 0 when none is known to exist.
func (w *World) ProbeTarget(pick func(n int) int) int {
	top := w.MaxSector()
	if top < 20 {
		return 0
	}
	for range 50 {
		s := 1 + pick(top)
		if !w.Seen(s) && w.Scanned[s] == nil {
			return s
		}
	}
	return 0
}

func sortedKeys[V any](m map[int]V) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
