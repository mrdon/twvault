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
// rival can easily pay (a twentieth of its credits) is paid; guards it
// beats by GuardMargin with fighters to spare (a quarter kept, at
// least HuntKeep) are fought. Otherwise it reports false and the
// sector is marked danger, so the rival stops trying it.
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
	if e.Mode == "toll" && int64(toll)*20 <= w.Wealth() {
		if _, err := r.Do(ctx, "pay_toll", nil); err == nil {
			r.Logf("breach: paid %d's toll of %d in %d", guards, toll, sector)
			return true
		}
	}
	spare := w.Fighters() - max(knobs.K.HuntKeep, w.Fighters()/4)
	if w.Mined(sector) || guards*knobs.K.GuardMargin/10 > spare || w.InPod() {
		w.MarkDanger(sector)
		return false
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
	if atEncounter(r) {
		w.MarkDanger(sector)
		return false // settle retreats
	}
	return true
}
