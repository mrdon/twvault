package pairtrader

import (
	"slices"

	"github.com/mrdon/twvault/internal/events"
)

// The bot's map: what sector events have shown it, nothing more.

// Pair is two adjacent ports to trade between: buy Product at Buy, sell
// it at Sell next door.
type Pair struct {
	Buy, Sell int
	Product   string
}

// productIndex is a product's place in a port's trade string ("BSS").
var productIndex = map[string]int{"fuel_ore": 0, "organics": 1, "equipment": 2}

// findPair returns two known ports next to each other, warps both ways,
// where one sells what the other buys. Equipment pays best, then
// organics, then fuel ore.
func findPair(known map[int]*events.Sector) *Pair {
	var best *Pair
	rank := func(p string) int { return productIndex[p] }
	ids := make([]int, 0, len(known))
	for id := range known {
		ids = append(ids, id)
	}
	slices.Sort(ids) // map order is random; keep runs alike
	for _, a := range ids {
		sa := known[a]
		if sa.Port == nil || len(sa.Port.Trade) != 3 {
			continue
		}
		for _, b := range sa.Warps {
			sb := known[b]
			if sb == nil || sb.Port == nil || len(sb.Port.Trade) != 3 || !slices.Contains(sb.Warps, a) {
				continue
			}
			for p, i := range productIndex {
				if sa.Port.Trade[i] == 'S' && sb.Port.Trade[i] == 'B' &&
					(best == nil || rank(p) > rank(best.Product)) {
					best = &Pair{Buy: a, Sell: b, Product: p}
				}
			}
		}
	}
	return best
}

// path returns the sectors to move through, in order, to reach the
// nearest sector for which want is true, over known warps; nil if none
// is reachable. The first sector is a warp from here.
func path(known map[int]*events.Sector, here int, want func(int) bool) []int {
	prev := map[int]int{here: here}
	queue := []int{here}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		if s != here && want(s) {
			var p []int
			for ; s != here; s = prev[s] {
				p = append([]int{s}, p...)
			}
			return p
		}
		sec := known[s]
		if sec == nil {
			continue // not seen: its warps are unknown
		}
		for _, w := range sec.Warps {
			if _, ok := prev[w]; !ok {
				prev[w] = s
				queue = append(queue, w)
			}
		}
	}
	return nil
}
