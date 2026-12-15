package goals

import (
	"context"
	"slices"
	"strings"

	"github.com/mrdon/twvault/internal/events"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// minBelief is the confidence (0-100) a site's bubble or corridor needs
// before the rival spends a course plot testing it for a back door; the
// same bar as a hiding place (world.styleBonus).
const minBelief = 50

// chooseSite picks where the next planet goes (world.BaseSites): a
// bubble (one entrance) or a two-entrance sector, by a persona-weighted
// roll. A defender likes the bubble, whose one entrance it can guard;
// an explorer or a bold rival the two-entrance spot, which hunters
// probing every dead end look at less. Not near a base someone found
// (world.Burned: whoever found it knows the way). Within the kind, the nearest
// to Terra, where the colonists come from: one of the nearest three by
// the seed, so rivals don't all crowd into the same dead end.
func chooseSite(r *agent.Rival) bool {
	e := &r.W.Estate
	var bubbles, passes []world.Site
	for _, s := range r.W.BaseSites() {
		if s.Belief < minBelief || claimed(r.W, s.Sector) || r.W.Burned(s.Sector, siteBuffer) {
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

// claimed says whether a site is in another trader's reach: its
// fighters seen within siteBuffer hops (a warlord's realm, whose owner
// raids what it finds), or another trader's planet in the sector or
// next to it (whose owner comes and goes, and may be a raider). Below
// level 2 anyone lands on a planet and claims it, and in seasons a
// warlord claimed a merchant's planet built beside its fighters twice
// before either had a citadel, 400 turns of colonists and products
// lost; two rivals built in the same bubble on the same day, and the
// warlord among them claimed the other's. A veteran builds out of
// other traders' sight.
func claimed(w *world.World, s int) bool {
	return within(w, s, siteBuffer, func(x, d int) bool {
		v := w.Sectors[x]
		if v == nil {
			return false
		}
		if v.Fighters != nil && v.Fighters.Count > 0 && v.Fighters.Owner != "yours" {
			return true
		}
		return d <= 1 && slices.ContainsFunc(v.Planets, func(p events.Planet) bool {
			return !strings.EqualFold(p.Name, "Terra") && !w.Owns(x, p.Name)
		})
	})
}

// within says whether f holds for any sector at most hops from s over
// known warps, nearest first; f gets the sector and its distance.
func within(w *world.World, s, hops int, f func(sector, dist int) bool) bool {
	dist := map[int]int{s: 0}
	queue := []int{s}
	for len(queue) > 0 {
		x := queue[0]
		queue = queue[1:]
		if f(x, dist[x]) {
			return true
		}
		if dist[x] == hops {
			continue
		}
		for _, n := range w.Neighbours(x) {
			if _, ok := dist[n]; !ok {
				dist[n] = dist[x] + 1
				queue = append(queue, n)
			}
		}
	}
	return false
}

// raiderNear says whether planet pl is in a raider's reach: another
// trader's realm or planet near it (claimed), or its treasury emptied
// lately by someone the game doesn't name (world.Planet.Robbed). Below
// level 2 such a raider lands and empties the treasury: in seasons a
// pirate took 1.6M and 1.8M from merchants' level 1 citadels on days
// 10-11, and came back for more.
func raiderNear(w *world.World, pl *world.Planet) bool {
	return claimed(w, pl.Sector) || w.Age(pl.Robbed) <= knobs.K.GrudgeDays
}

// siteBuffer is how many hops from other traders' fighters a base is
// built.
const siteBuffer = 2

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
