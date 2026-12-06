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
	path, fewest := r.W.Detour(to, r.TurnWorth(), r.P.TollWeight(), r.P.TollDetour())
	if path == nil {
		return false, nil, nil
	}
	r.Logf("detour: to %d in %d moves, not %d, around tolls", to, len(path), fewest)
	for _, s := range path {
		if d, err = r.Do(ctx, "move", map[string]any{"sector": s}); err != nil {
			break
		}
	}
	return true, d, err
}
