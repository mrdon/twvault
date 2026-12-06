package goals

import (
	"context"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// minBelief is the confidence (0-100) a site's bubble or corridor needs
// before the rival spends a course plot testing it for a back door; the
// same bar as a hiding place (world.styleBonus).
const minBelief = 50

// chooseSite picks where the next planet goes (world.BaseSites): a
// bubble (one entrance) or a two-entrance sector, by a persona-weighted
// roll. A defender likes the bubble, whose one entrance it can guard;
// an explorer or a bold rival the two-entrance spot, which hunters
// probing every dead end look at less. Within the kind, the nearest
// to Terra, where the colonists come from: one of the nearest three by
// the seed, so rivals don't all crowd into the same dead end.
func chooseSite(r *agent.Rival) bool {
	e := &r.W.Estate
	var bubbles, passes []world.Site
	for _, s := range r.W.BaseSites() {
		if s.Belief < minBelief || claimed(r.W, s.Sector) {
			continue
		}
		if s.Bubble {
			bubbles = append(bubbles, s)
		} else {
			passes = append(passes, s)
		}
	}
	wb, wp := 1+r.P.Defend, 1+(r.P.Explore+r.P.Boldness)/2
	pick := bubbles
	if len(bubbles) == 0 || len(passes) > 0 && r.Rand.IntN(wb+wp) >= wb {
		pick = passes
	}
	if len(pick) == 0 {
		return false
	}
	s := pick[r.Rand.IntN(min(3, len(pick)))]
	e.Site = s.Sector
	r.Logf("site: %d (bubble %v, entrances %v, %d hops from Sol; %d bubbles, %d two-entrance known)",
		s.Sector, s.Bubble, s.Entrances, s.FromSol, len(bubbles), len(passes))
	return true
}

// claimed says whether another trader's fighters were seen in a site or
// next to it: a warlord's realm, whose owner raids what it finds. Below
// level 2 anyone lands on a planet and claims it, and in seasons a
// warlord claimed a merchant's planet built beside its fighters twice
// before either had a citadel, 400 turns of colonists and products
// lost. A veteran builds out of other traders' sight.
func claimed(w *world.World, s int) bool {
	for _, n := range append([]int{s}, w.Neighbours(s)...) {
		if v := w.Sectors[n]; v != nil && v.Fighters != nil && v.Fighters.Count > 0 && v.Fighters.Owner != "yours" {
			return true
		}
	}
	return false
}

// confirmSite runs the back-door test (hide.go) on the chosen site. A
// site that fails it, or that the plotter could not settle, is dropped
// and another chosen: a base is only built where the test passed.
func confirmSite(ctx context.Context, r *agent.Rival) error {
	e := &r.W.Estate
	ok, err := backdoorTest(ctx, r, e.Site)
	if !ok || !r.W.SpotConfirmed(e.Site) {
		r.Logf("site: %d not confirmed", e.Site)
		e.Site = 0
	} else {
		r.Logf("site: %d confirmed", e.Site)
	}
	return err
}
