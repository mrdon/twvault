package goals

import (
	"context"
	"errors"
	"math"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// A raiding rival (a pirate, a warlord: Raid from PlanetRaidFrom) takes
// other traders' planets it has seen (world/prizes.go). Below a level 2
// citadel anyone lands; from level 2 the planet's fighters stop the
// landing, and it fights them a round at a time from the encounter,
// shields first at level 5 (docs/events.md, measured December 2026).
// It judges them where it learns them, at the encounter: each planet
// fighter costs about PlanetLoss tenths over its ship's odds, each
// shield ShieldLoss over its odds, and it attacks only with that, and
// PlanetMargin over, to spare, and when what it loses is worth less
// than what it hopes to find. Landed, it empties the treasury (anyone
// may) and, if its persona keeps what it takes (PlanetClaim), claims
// the planet; otherwise it leaves it to its owner to fill again.

// RaidsPlanets says whether a persona raids other traders' planets.
func RaidsPlanets(p agent.Persona) bool {
	return knobs.K.PlanetTrips > 0 && p.Raid >= knobs.K.PlanetRaidFrom
}

// keepsPlanets says whether a raider claims the planets it takes.
func keepsPlanets(p agent.Persona) bool { return p.Build+p.Defend >= knobs.K.PlanetClaim }

// planetCost is the fighters the rival expects to lose taking pr, as it
// last saw its defences, in the ship it flies.
func planetCost(w *world.World, pr *world.Prize) int {
	odds := 1.0
	if c, ok := CurrentShip(w); ok && c.OffensiveOdds > 0 {
		odds = c.OffensiveOdds
	}
	n := float64(pr.Fighters)*float64(knobs.K.PlanetLoss)/10/odds + float64(pr.Shields)*float64(knobs.K.ShieldLoss)/odds
	return int(math.Ceil(n))
}

// raidSpare is the fighters a raider may send: all but what a hunter
// never sends, and a quarter kept for the trip home.
func raidSpare(w *world.World) int {
	return w.Fighters() - max(knobs.K.HuntKeep, w.Fighters()/4)
}

// planetHope is the credits the rival hopes to take from pr:
// PlanetHope scaled by Boldness for one it hasn't landed on lately
// (an owner fills its treasury), else the treasury it saw (nothing
// without a citadel). A raider that keeps what it takes hopes for the
// planet too: at least the unseen hope.
func planetHope(w *world.World, p agent.Persona, pr *world.Prize) int64 {
	unseen := int64(knobs.K.PlanetHope) * int64(max(p.Boldness, 1)) / 5
	hope := unseen
	if pr.Known && pr.Seen != "" && w.Age(pr.Seen) < 3*knobs.K.PlanetRetry {
		hope = 0
		if pr.Citadel > 0 {
			hope = pr.Treasury
		}
	}
	if keepsPlanets(p) {
		hope = max(hope, unseen)
	}
	return hope
}

// takeable says whether the rival would fight pr's defences as it last
// saw them: it has the fighters, with the margin, and they are worth
// less than the hope. A planet with none is always worth a look.
func takeable(w *world.World, p agent.Persona, pr *world.Prize) bool {
	cost := planetCost(w, pr)
	if planetHope(w, p, pr) <= 0 {
		return false // seen lately, with nothing to take
	}
	if cost == 0 {
		return true
	}
	price := int64(w.Prices["fighters"])
	if price == 0 {
		price = int64(guessPrice["fighters"])
	}
	return cost*knobs.K.PlanetMargin/10 <= raidSpare(w) && int64(cost)*price <= planetHope(w, p, pr)
}

// PickPrize is the planet to raid next: of those seen, not tried in
// PlanetRetry days, in reach and judged takeable, the one with the most
// hoped for per turn of travel; nil for none.
func PickPrize(w *world.World, p agent.Persona) *world.Prize {
	var best *world.Prize
	var bestScore int64
	for _, pr := range w.Prizes() {
		if pr.Tried != "" && w.Age(pr.Tried) < knobs.K.PlanetRetry || w.Unsafe(pr.Sector) {
			continue
		}
		t := turnsTo(w, pr.Sector)
		if t > knobs.K.PlanetTurns || t+knobs.K.BankTurns > w.Turns() || !takeable(w, p, pr) {
			continue
		}
		if sc := planetHope(w, p, pr) / int64(t+5); best == nil || sc > bestScore {
			best, bestScore = pr, sc
		}
	}
	return best
}

// Plunder raids one planet: goes there, lands, fights its fighters if
// they stop it and they are worth fighting, then takes the treasury and
// claims the planet as the persona says, and lifts off.
type Plunder struct {
	prize           *world.Prize
	moves, lands    int
	rounds          int
	looted, claimed bool
	done            bool
}

func (*Plunder) Name() string { return "plunder" }

func (g *Plunder) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if g.prize == nil {
		if g.prize = PickPrize(w, r.P); g.prize == nil {
			return agent.Done, nil
		}
		g.prize.Tried = w.Date.Format("2006-01-02")
		r.Logf("plunder: heading for %s in %d (owner %q, citadel %d, %d fighters, %d shields, treasury %d; %d fighters aboard)",
			g.prize.Name, g.prize.Sector, g.prize.Owner, g.prize.Citadel, g.prize.Fighters, g.prize.Shields, g.prize.Treasury, w.Fighters())
	}
	switch {
	case w.OnPrize() != nil:
		return g.loot(ctx, r, w.OnPrize())
	case w.Landed() != nil:
		// Its own planet after all (or one it just claimed).
		_, err := r.Do(ctx, "liftoff", nil)
		return agent.Done, err
	case atEncounter(r) && w.Encounter.Kind == "planet":
		return g.fight(ctx, r)
	case g.done:
		return agent.Done, nil
	}
	if here, err := travel(ctx, r, g.prize.Sector); !here {
		if g.moves++; g.moves > 4 || agent.NoRoute(err) || unsafe(err) {
			r.Logf("plunder: no way to %d: %v", g.prize.Sector, err)
			return agent.Done, nil
		}
		return agent.Running, err
	}
	if g.lands++; g.lands > 2 {
		r.Logf("plunder: could not land on %s", g.prize.Name)
		return agent.Done, nil
	}
	args := map[string]any{"name": g.prize.Name}
	if g.prize.Number > 0 {
		args = map[string]any{"planet": g.prize.Number}
	}
	_, err := r.Do(ctx, "land", args)
	var f *agent.Failed
	switch {
	case err == nil:
		if w.OnPrize() == nil && w.Landed() == nil {
			// No owner shown: nobody's planet, nothing to take.
			g.done = true
			_, err = r.Do(ctx, "liftoff", nil)
		}
		return agent.Running, err
	case errors.As(err, &f) && f.Done.Reason == events.ReasonBlocked && atEncounter(r):
		return agent.Running, nil // its fighters: judged next step
	case errors.As(err, &f):
		// Its owner's ship parked in the sector, or it is gone.
		r.Logf("plunder: %s: %v", g.prize.Name, err)
		return agent.Done, nil
	}
	return agent.Running, err
}

// fight judges the planet's defences at its encounter, and fights or
// retreats.
func (g *Plunder) fight(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w, pr := r.W, g.prize
	cost := planetCost(w, pr)
	spare := raidSpare(w)
	if !takeable(w, r.P, pr) || g.rounds >= knobs.K.HuntRounds {
		r.Logf("plunder: %s too strong: %d fighters, %d shields would cost %d of my %d", pr.Name, pr.Fighters, pr.Shields, cost, w.Fighters())
		g.done = true
		_, err := r.Do(ctx, "retreat", nil)
		return agent.Done, err
	}
	g.rounds++
	send := min(spare, max(cost*knobs.K.PlanetMargin/10, 1))
	r.Logf("plunder: attacking %s's %d fighters, %d shields with %d of my %d", pr.Name, pr.Fighters, pr.Shields, send, w.Fighters())
	_, err := r.Do(ctx, "attack", map[string]any{"fighters": send})
	return agent.Running, err
}

// loot takes what the rival came for, once landed: the treasury, then
// the planet itself if it keeps what it takes.
func (g *Plunder) loot(ctx context.Context, r *agent.Rival, pr *world.Prize) (agent.Status, error) {
	g.done = true
	if !g.looted {
		g.looted = true
		if pr.Citadel > 0 && pr.Treasury > 0 {
			before := r.W.Estate.Plunder.Stolen
			_, err := r.Do(ctx, "treasury", map[string]any{"withdraw": "all"})
			r.Logf("plunder: took %d credits from %s's treasury on %s", r.W.Estate.Plunder.Stolen-before, pr.Owner, pr.Name)
			return agent.Running, err
		}
	}
	if !g.claimed && keepsPlanets(r.P) {
		g.claimed = true
		owner := pr.Owner
		_, err := r.Do(ctx, "claim", nil)
		if err == nil {
			r.Logf("plunder: claimed %s in %d from %s", pr.Name, pr.Sector, owner)
		}
		return agent.Running, err
	}
	r.Logf("plunder: leaving %s to %s", pr.Name, pr.Owner)
	_, err := r.Do(ctx, "liftoff", nil)
	return agent.Done, err
}
