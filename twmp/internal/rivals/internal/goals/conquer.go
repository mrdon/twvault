package goals

import (
	"context"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// Two realms meet. Toll fighters are a realm's (nobody else leaves them:
// a parked trader's guards are defensive), and a sector held by another
// is closed to a warlord's claims, so where a second rival reaches for
// area (a baron or careful trader may) the two walled each other in and
// paid each other's tolls all day. A veteran takes the other's thin
// stacks instead: a sector won counts once for it and once against the
// other, and the toll it would have paid there is paid no more.
//
// So a warlord stopped by another's toll fighters in a sector it could
// otherwise claim fights them when it carries enough to beat them
// (knobs.K.GuardMargin tenths of the guards) and to hold the sector
// after (holdFighters), and drops its own there at once; and its claim
// trips count such sectors among those to claim (conquerable), up to
// knobs.K.ConquerMax guards. The fight costs it the guards' worth of
// fighters or so (a StarMaster's odds are 1.4): a sector won from a
// realm of 60 a sector costs about twice an empty one, and is worth
// twice in a race.

// conquerable says whether sector s is held by another's toll fighters
// (seen there) that the warlord could beat and replace now, the sector
// being one it could otherwise claim.
func conquerable(w *world.World, p agent.Persona, s int) bool {
	sec := w.Sectors[s]
	if sec == nil || !hostileFighters(sec) || !takeMode(w, s, sec.Fighters.Mode) || sec.Fighters.Count > knobs.K.ConquerMax {
		return false
	}
	return claimableBut(w, s) && claimSpare(w, p) >= conquerNeed(p, sec.Fighters.Count)
}

// takeMode says whether a warlord takes sector s from fighters in mode:
// another realm's toll fighters anywhere, and any but offensive ones
// in a sector that was its own. Rivals reaching for area took 71 of a
// warlord's sectors in a round of mixed seasons, often with defensive
// fighters (a bold rival's), and it never took them back.
func takeMode(w *world.World, s int, mode string) bool {
	return mode == "toll" || mode == "defensive" && w.IsClaimed(s)
}

// conquerNeed is the fighters a warlord carries to take a sector from
// guards: enough to beat them and to hold it after.
func conquerNeed(p agent.Persona, guards int) int {
	return guards*knobs.K.GuardMargin/10 + holdFighters(p)
}

// Conquer answers another's toll fighters that stopped a warlord's ship
// in sector s: it fights them, if conquerable, and claims the sector
// with its own. It says whether it fought; the encounter is over if the
// guards fell, and the rival is back at the command prompt.
func Conquer(ctx context.Context, r *agent.Rival, e *events.Encounter, s int) (bool, error) {
	w, p := r.W, r.P
	if !Warlord(w, p) || w.InPod() || e == nil || e.Fighters == nil || !takeMode(w, s, e.Mode) || e.Who == "" {
		return false, nil
	}
	guards := *e.Fighters
	if guards > knobs.K.ConquerMax || !claimableBut(w, s) || claimSpare(w, p) < conquerNeed(p, guards) {
		return false, nil
	}
	r.Logf("realm: taking %d from %s (%d %s fighters) with %d", s, e.Who, guards, e.Mode, w.Fighters())
	for i := 0; i < knobs.K.HuntRounds && guards > 0; i++ {
		send := min(w.Fighters()-holdFighters(p), max(1, guards*knobs.K.GuardMargin/10))
		if send <= 0 {
			break
		}
		if _, err := r.Do(ctx, "attack", map[string]any{"fighters": send}); err != nil {
			return true, err
		}
		c := w.LastCombat
		if c == nil || c.EnemyLeft == nil {
			break // no result shown: leave it to the reflexes
		}
		guards = *c.EnemyLeft
	}
	if guards > 0 {
		r.Logf("realm: %d still holds %d of %s's fighters", s, guards, e.Who)
		return true, nil
	}
	// The combat showed none left: the sector is open, whatever its
	// last display said.
	if sec := w.Sectors[s]; sec != nil {
		sec.Fighters = nil
	}
	w.Realm.Taken++
	hold := holdIn(w, p, s)
	if w.Here != s || claimSpare(w, p) < hold {
		hold = holdFighters(p)
	}
	if w.Here != s || claimSpare(w, p) < hold {
		return true, nil
	}
	d, err := r.Do(ctx, "deploy", map[string]any{"item": "fighters", "count": hold, "mode": claimMode(p)})
	if d != nil && d.OK {
		w.Claim(s, hold)
		r.Logf("realm: took %d; %d sectors", s, len(w.Claims()))
	}
	return true, ignoreFailed(err)
}
