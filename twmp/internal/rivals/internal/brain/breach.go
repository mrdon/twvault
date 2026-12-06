package brain

import (
	"context"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/goals"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
)

// breach answers fighters that stopped the ship by getting past them
// when that is cheap, as a player would; one fighter dropped in a
// sector must not wall it off for a whole fleet of rivals. A toll the
// rival can easily pay (a twentieth of all it has, treasuries
// included, from the credits aboard) is paid; guards it beats by
// GuardMargin with fighters to spare (a quarter kept, at least
// HuntKeep) are fought. Otherwise it reports false and the sector is
// marked danger, so the rival stops trying it. A ship's hail met on
// the way through (a Ferrengi beside the guards) is settle's: breach
// reports false and leaves the sector as it is.
func breach(ctx context.Context, r *agent.Rival) bool {
	w, e := r.W, r.W.Encounter
	if e == nil || e.Kind == "ship" || e.Kind == "planet" || e.Fighters == nil {
		return false
	}
	sector := w.Here
	if e.Sector != nil {
		sector = *e.Sector
	}
	guards := *e.Fighters
	// A warlord takes another realm's sector rather than pay its toll,
	// when it can (goals/conquer.go).
	if fought, err := goals.Conquer(ctx, r, e, sector); fought {
		if err != nil {
			r.Logf("breach: %v", err)
		}
		if !atEncounter(r) {
			return true
		}
	}
	// The game names the toll only once asked to pay it: 5 credits a
	// fighter in 1.03d (measured December 2026).
	toll := guards * 5
	if e.Toll != nil {
		toll = *e.Toll
	}
	spare := w.Fighters() - max(knobs.K.HuntKeep, w.Fighters()/4)
	fightable := !w.Mined(sector) && !w.InPod() && guards*knobs.K.GuardMargin/10 <= spare
	// Money in treasuries is as much the rival's as the bank's: blind
	// to it, merchants with their money in planets retreated from
	// tolls inside a warlord's realm, one after another.
	if e.Mode == "toll" && w.Credits() >= int64(toll) && int64(toll)*20 <= w.Wealth()+w.Treasuries() &&
		!(fightable && stackWorthFighting(r, sector, guards)) {
		_, err := r.Do(ctx, "pay_toll", nil)
		switch {
		case err == nil:
			r.Logf("breach: paid %d's toll of %d in %d", guards, toll, sector)
			return true
		case hailedNow(r):
			r.Logf("breach: paid %d's toll of %d in %d; hailed", guards, toll, sector)
			return false // the hail is settle's
		}
	}
	if !fightable {
		w.MarkDanger(sector)
		return false
	}
	if e.Mode == "toll" {
		r.Logf("breach: toll stack of %d in %d: fighting it, %d paid there today", guards, sector, w.TollsPaid[sector])
	}
	r.Logf("breach: fighting %d guards of %s in %d with %d fighters", guards, e.Who, sector, w.Fighters())
	for i := 0; i < knobs.K.HuntRounds && atEncounter(r); i++ {
		if _, err := r.Do(ctx, "attack", map[string]any{"fighters": min(spare, max(guards*knobs.K.GuardMargin/10, 1))}); err != nil {
			r.Logf("breach: %v", err)
			break
		}
		if c := w.LastCombat; c != nil && c.EnemyLeft != nil {
			guards = *c.EnemyLeft
		}
		spare = w.Fighters() - max(knobs.K.HuntKeep, w.Fighters()/4)
		if guards*knobs.K.GuardMargin/10 > spare {
			break
		}
	}
	switch {
	case hailedNow(r):
		return false // the guards are gone; their Ferrengi hails: settle's
	case atEncounter(r):
		w.MarkDanger(sector)
		return false // settle retreats
	}
	return true
}

// hailedNow says whether a ship hails the rival now: met as a toll was
// paid or guards destroyed (the engine ends those actions blocked).
func hailedNow(r *agent.Rival) bool { return atEncounter(r) && r.W.Encounter.Kind == "ship" }

// stackWorthFighting says whether a trader should fight a toll stack it
// could pay: one on the way it works, where the tolls it paid today
// come to knobs.K.TollFight percent of the fighters fighting it costs
// (guards fight about 1:1 in losses, at the StarDock's price), so the
// passes still to come would pay for it again. Off by default (0):
// a trader changes pairs many times a day, so a stack it paid 16 times
// was passed only about 4 times more, and fighting (some 50 fighters,
// 8,000 credits, for 55 guards) cost merchants about 0.9M a season
// in warlord + 2 merchant seasons (December 2026).
func stackWorthFighting(r *agent.Rival, sector, guards int) bool {
	if knobs.K.TollFight <= 0 {
		return false
	}
	cost := int64(guards) * goals.Price(r.W, "fighters")
	return int64(r.W.TollsPaid[sector])*100 >= cost*int64(knobs.K.TollFight)
}
