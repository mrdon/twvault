package brain

import (
	"context"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/goals"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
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
	margin := knobs.K.GuardMargin
	// A toll stack worth destroying is fought with breakout's margin:
	// the fighters sent beyond the losses come back (stackWorthFighting).
	stack := e.Mode == "toll" && !w.Mined(sector) && !w.InPod() && guards*breakMargin/10 <= spare &&
		stackWorthFighting(r, sector, guards, e.Who)
	if stack {
		margin = breakMargin
	}
	fightable := !w.Mined(sector) && !w.InPod() && guards*margin/10 <= spare
	// Money in treasuries is as much the rival's as the bank's: blind
	// to it, merchants with their money in planets retreated from
	// tolls inside a warlord's realm, one after another.
	if e.Mode == "toll" && w.Credits() >= int64(toll) && int64(toll)*20 <= w.Wealth()+w.Treasuries() && !stack {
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
	if stack {
		paid, days := w.DailyToll(sector)
		w.Fights.Stacks++
		r.Logf("breach: toll stack of %d in %d: fighting it, %d paid there a day for %d days", guards, sector, paid, days)
	}
	r.Logf("breach: fighting %d guards of %s in %d with %d fighters", guards, e.Who, sector, w.Fighters())
	for i := 0; i < knobs.K.HuntRounds && atEncounter(r); i++ {
		if _, err := r.Do(ctx, "attack", map[string]any{"fighters": min(spare, max(guards*margin/10, 1))}); err != nil {
			r.Logf("breach: %v", err)
			break
		}
		if c := w.LastCombat; c != nil && c.EnemyLeft != nil {
			guards = *c.EnemyLeft
		}
		spare = w.Fighters() - max(knobs.K.HuntKeep, w.Fighters()/4)
		if guards*margin/10 > spare {
			break
		}
	}
	switch {
	case hailedNow(r):
		w.ForgetToll(sector)
		return false // the guards are gone; their Ferrengi hails: settle's
	case atEncounter(r):
		w.MarkDanger(sector)
		return false // settle retreats
	}
	w.ForgetToll(sector)
	return true
}

// hailedNow says whether a ship hails the rival now: met as a toll was
// paid or guards destroyed (the engine ends those actions blocked).
func hailedNow(r *agent.Rival) bool { return atEncounter(r) && r.W.Encounter.Kind == "ship" }

// stackWorthFighting says whether a rival should destroy a toll stack
// it could pay. Measured (December 2026, an emulator scenario: a
// trader against toll stacks of 25-800 beside the StarDock, sending
// 1-3 times the guards an attack), a stack costs about guards / odds
// fighters to destroy, whatever the stack's size or the fighters sent
// (those beyond the losses come back): 1.25 a guard for a Merchant
// Freighter (odds 0.8), 0.9 for an Orion (1.1), 0.7 for a StarMaster
// (1.4). A toll is 5 credits a guard, so a stack costs as much to
// destroy as 30-50 passes pay it, and the warlord rebuilds it in a
// trip. So:
//
//   - a trader fights a stack it has paid on knobs.K.TollFight days or
//     more (a way it keeps working) when fighting costs less than that
//     many days of its tolls there: the passes still to come pay for
//     it, and the realm loses what the trader would have fed it;
//   - a hunter with knobs.K.PirateStacks fighters or more fights, at
//     most knobs.K.PirateDay a day, the stacks a trader would and the
//     area leader's (leaderStack). It fought every stack in its way
//     (round 3: 155-326 a season, 55% of what the warlord bought, at
//     11,000 of its own fighters), and the realm it hindered never
//     reached a fifth of the map, so no area win was in sight for
//     anyone to stop.
func stackWorthFighting(r *agent.Rival, sector, guards int, owner string) bool {
	w := r.W
	hunter := r.P.Hunts() && knobs.K.PirateStacks > 0 && w.Fighters() >= knobs.K.PirateStacks
	if hunter && w.Fights.Stacks >= knobs.K.PirateDay {
		return false
	}
	if hunter && leaderStack(w, guards, owner) {
		return true
	}
	if knobs.K.TollFight <= 0 {
		return false
	}
	paid, days := w.DailyToll(sector)
	return days >= knobs.K.TollFight && stackCost(w, guards) < int64(paid)*int64(knobs.K.TollFight)
}

// leaderStack says whether a toll stack of guards is the area leader's
// that a hunter should destroy: its owner holds the most stacks the
// hunter has seen, at least knobs.K.PirateLead percent of the sectors
// it has seen (a realm on its way to the area win), and the stack is
// at most knobs.K.PirateMax guards. A stack costs about guards / odds
// fighters to destroy at any size, and takes one sector from the
// realm whatever its size: a thick one is a poor trade, so it pays.
func leaderStack(w *world.World, guards int, owner string) bool {
	if owner == "" || guards > knobs.K.PirateMax {
		return false
	}
	leader, pct := w.TollLeader()
	return leader == owner && pct >= knobs.K.PirateLead
}

// stackCost is what destroying a stack of guards costs in fighters, at
// the StarDock's price: guards / the ship's offensive odds.
func stackCost(w *world.World, guards int) int64 {
	odds := 1.0
	if c, ok := goals.CurrentShip(w); ok && c.OffensiveOdds > 0 {
		odds = c.OffensiveOdds
	}
	return int64(float64(guards) / odds * float64(goals.Price(w, "fighters")))
}
