package probeplan

import (
	"cmp"
	"slices"
)

// Launch is how well n probes would do launched from a sector.
type Launch struct {
	Sector  int
	Value   float64
	Sectors int
}

// Rank plans n probes from each of the sectors the caller could launch
// from, best first (ties to the earlier candidate: the caller lists
// them nearest first). It weighs each launch sector alone; where to go
// in which order, launching some probes here and the rest elsewhere,
// is the player's call.
func Rank(g Graph, from []int, n int, o Sight) []Launch {
	out := make([]Launch, 0, len(from))
	for _, s := range from {
		p := Make(g, s, n, o)
		out = append(out, Launch{Sector: s, Value: p.Value, Sectors: p.Sectors})
	}
	slices.SortStableFunc(out, func(a, b Launch) int { return cmp.Compare(b.Value, a.Value) })
	return out
}
