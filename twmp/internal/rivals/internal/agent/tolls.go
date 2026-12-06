package agent

import (
	"context"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
)

// A trader meets toll fighters as a player would (world/tolls.go): it
// pays when the way through is the way, and keeps out when a short
// detour exists. The game's autopilot takes some shortest course and
// stops at every toll on it, so where every shortest course the rival
// knows crosses more tolls than a way around, it walks that way a
// sector at a time instead.

// TollWeight is the percent of a toll the rival counts it at, leaned
// by Hoard and Caution: a hoarder grudges the money, a cautious trader
// the stop under someone else's guns. A merchant (Hoard 7, Caution 4)
// counts it at 105%, a careful trader 130%, a reckless one 65%.
func (p Persona) TollWeight() int {
	return knobs.K.TollWeight * (10 + p.Hoard + p.Caution()) / 20
}

// TollWeight is the percent of a toll the rival counts it at, on its
// ways and in picking a pair: its persona's, and knobs.K.TollRealmPct
// times that once others' toll fighters hold knobs.K.TollRealm percent
// of the sectors it has seen. A realm that big is a race for area fed
// by every toll paid in it: a veteran trades outside it, or where it
// is thin, even for a little less, and walks round its stacks, rather
// than pay it 15-25,000 a day (calibration, December 2026).
func (r *Rival) TollWeight() int {
	w := r.P.TollWeight()
	if knobs.K.TollRealm > 0 && r.W.TollShare() >= knobs.K.TollRealm {
		w = w * knobs.K.TollRealmPct / 100
	}
	return w
}

// TollDetour is the most moves the rival adds to a course to keep out
// of tolls, by its Caution.
func (p Persona) TollDetour() int { return Scale(knobs.K.TollDetour, p.Caution()) }

// TurnWorth is the credits the rival reckons a move costs it: what its
// pair promised a turn, or knobs.K.TollTurn before one did.
func (r *Rival) TurnWorth() int {
	if r.W.TurnWorth > 0 {
		return r.W.TurnWorth
	}
	return knobs.K.TollTurn
}

// detour walks the way around tolls to sector to, a sector at a time,
// when there is one worth it (world.Detour); ok false when the
// autopilot should go. It stops at the first move that fails, as the
// autopilot would, and the caller sees that move's result.
func (r *Rival) detour(ctx context.Context, to int) (ok bool, d *events.Done, err error) {
	path, fewest := r.W.Detour(to, r.TurnWorth(), r.TollWeight(), r.P.TollDetour())
	if path == nil {
		return false, nil, nil
	}
	// The rival's map may not be the game's: the autopilot's shortest
	// course from the detour's first toll can lead back through the
	// sector the detour left, whose detour leads back again. A season
	// had a merchant pay the same two tolls 52 times each so, 31,000
	// credits, then sit walled in for 12 days with nothing aboard. A
	// detour taken again from the same sector before the way there and
	// back could have been made is such a loop: the autopilot goes.
	key := [2]int{r.W.Here, to}
	if t, ok := r.W.Detoured[key]; ok && t-r.W.Turns() < 2*len(path) {
		return false, nil, nil
	}
	if r.W.Detoured == nil {
		r.W.Detoured = map[[2]int]int{}
	}
	r.W.Detoured[key] = r.W.Turns()
	r.Logf("detour: to %d in %d moves, not %d, around tolls", to, len(path), fewest)
	for _, s := range path {
		if d, err = r.Do(ctx, "move", map[string]any{"sector": s}); err != nil {
			break
		}
	}
	return true, d, err
}
