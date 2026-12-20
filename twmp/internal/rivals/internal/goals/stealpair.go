package goals

import (
	"slices"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// Sell-steal under the last-steal backport (fixes.LastSteal, as in
// TradeWars 2.0): the game remembers the sector of a trader's last
// steal this session and busts the next one there, so the one-port
// loop would be busted every second steal. Instead the rival works two
// ports a warp apart that both buy the product: sell and steal at one,
// move to the other, sell and steal, back. Without the backport the
// one-port loop stays: it saves the move (measured ~1.5x the credits a
// turn).

// pairStep keeps g on a workable pair and heads it for the port it did
// not last steal at. False, logged, when no pair is known: better to
// stop than walk into a sure bust.
func (g *SellSteal) pairStep(w *world.World, r *agent.Rival) bool {
	if !g.pairOK(w) {
		a, b, prod := choosePair(w, g.skip)
		if a == 0 {
			r.Logf("sell-steal: no two adjacent ports to work (last-steal)")
			return false
		}
		g.pair, g.product, g.port = [2]int{a, b}, prod, a
		r.Logf("sell-steal: working %s at %d and %d (stealing %d holds, experience %d, alignment %d)",
			prod, a, b, stealHolds(w, r.P), w.Experience(), w.Alignment())
	}
	if w.Crime.StoleAt == g.port {
		g.port = g.pair[0] + g.pair[1] - g.port // the other one
	}
	return true
}

// pairOK says the pair is still workable: a bust or a give-up at
// either port ends it.
func (g *SellSteal) pairOK(w *world.World) bool {
	if g.pair[0] == 0 {
		return false
	}
	for _, s := range g.pair {
		if w.Busted[s] || g.skip[s] || w.Unsafe(s) {
			return false
		}
	}
	return true
}

// choosePair is the nearest two known ports a warp apart (both ways,
// where the far one's warps are known) that buy a product worth
// stealing, best product first, the nearer port first; never one that
// busted the rival, was skipped, or lies in FedSpace.
func choosePair(w *world.World, skip map[int]bool) (int, int, string) {
	dist := w.Dist()
	for _, prod := range stolen {
		ok := func(s int) bool {
			_, reach := dist[s]
			return reach && !w.Busted[s] && !skip[s] && !w.Unsafe(s) && !w.FedSpace(s) && w.Buys(s, prod)
		}
		bestA, bestB, bestD := 0, 0, 1<<30
		for _, s := range w.SectorIDs() {
			if !ok(s) {
				continue
			}
			for _, t := range w.Warps(s) {
				if t == s || !ok(t) {
					continue
				}
				if w.WarpsKnown(t) != world.WarpsNone && !slices.Contains(w.Warps(t), s) {
					continue // one-way: the way back is longer
				}
				a, b := s, t
				if dist[b] < dist[a] || dist[b] == dist[a] && b < a {
					a, b = b, a
				}
				if d := dist[a]; d < bestD || d == bestD && a < bestA {
					bestA, bestB, bestD = a, b, d
				}
			}
		}
		if bestA != 0 {
			return bestA, bestB, prod
		}
	}
	return 0, 0, ""
}
