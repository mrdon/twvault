package goals

import (
	"context"
	"fmt"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// Hunting other traders' ships for the credits aboard (COMBAT facts in
// bot-playbook.md). A trader's ship stays where it quit until it plays
// again, so a ship seen today or yesterday is likely still there. The
// hunter picks a ship it can beat with a margin, goes there and attacks
// until the ship is destroyed or the fight turns, and looks along the
// trade lanes when it knows of none (prowl.go).
//
// The rules, so the season log can be followed:
//   - Never in FedSpace (sectors 1-10 and "The Federation", where the
//     Federation polices) nor the StarDock's sector, nor where more
//     mines were seen than its shields take (MineHit), nor a pod.
//   - A ship's defence is its fighters as last seen times its odds, plus
//     the most shields its class carries (shields are never shown),
//     over the hunter's odds; the hunter needs HuntMargin tenths of that
//     above HuntKeep. Guards in its sector need GuardMargin tenths more.
//   - A trader whose ship it destroyed rests HuntRest days, unless it
//     has a grudge: a pirate that farms one victim daily ends that
//     trader's game.
//   - Grudges first, then rich-looking traders (experience, a ship with
//     holds), then the nearest.

// Hunt spends up to Turns of the day hunting.
type Hunt struct {
	Turns int
	// Only, if set, is the one trader this hunt is after, with no
	// prowling: the way back from a same-day arming trip (arm.go).
	Only string
	// ArmFor is the trader this hunt ended to arm for (arm.go), ""
	// if none; Left is the hunt's turns unspent when it ended.
	ArmFor string
	Left   int

	start, base int
	ranked      bool
	target      *world.Prey
	rounds      int
	tried       map[string]bool // traders given up on (or destroyed) today
	prowl       prowl
	fired       int // the sector a photon was fired into for the target
	pursuit     pursuit
	contact     bool // attacked a ship this hunt
}

func (*Hunt) Name() string { return "hunt" }

func (g *Hunt) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if g.tried == nil {
		g.start, g.base, g.tried = w.Turns(), w.Fights.HuntTurns, map[string]bool{}
		r.Logf("hunt: %d turns, %d fighters, %d shields", g.Turns, w.Fighters(), w.Shields())
		if t, ok := quarry(w); ok {
			if c, ok := CurrentShip(w); ok {
				r.Logf("hunt: armed for %s (%s, %d fighters seen in %d): wants %d, carries %d of %d", t.Name, t.ShipType, t.Fighters, t.Sector, armyFor(w, t, c), w.Fighters(), c.MaxFighters)
			}
		}
	}
	defer func() { w.Fights.HuntTurns = g.base + g.start - w.Turns() }()
	switch {
	case g.start-w.Turns() >= g.Turns:
		return g.over(r, "turns spent")
	case !Armed(w) || w.InPod():
		return g.over(r, "not armed")
	case WantBank(w):
		return g.over(r, "time to bank")
	}
	if !g.ranked {
		// The rankings list every trader's experience: a hint at who
		// has traded enough to be rich. They cost no turns.
		g.ranked = true
		if _, err := r.Do(ctx, "rankings", nil); err != nil {
			r.Logf("hunt: rankings: %v", err)
		}
		return agent.Running, nil
	}
	if g.target == nil {
		var arm string
		g.target, arm = pickTarget(r, g.tried, g.Only)
		g.rounds, g.fired, g.pursuit = 0, 0, pursuit{}
		if arm != "" && g.Only == "" && g.ArmFor == "" {
			g.ArmFor = arm // after any ship it can take now
		}
		if g.target == nil && g.ArmFor != "" {
			return g.over(r, "arming for "+g.ArmFor)
		}
	}
	if g.target == nil && g.Only != "" && !g.tried[g.Only] && w.Victims[g.Only] == w.Date.Format("2006-01-02") {
		// Its ship destroyed, its pod is the one to find (leader.go).
		if ok, err := g.prowl.step(ctx, r); ok {
			return agent.Running, err
		}
	}
	if g.target == nil && g.Only != "" {
		if g.tried[g.Only] {
			return g.over(r, "done with "+g.Only)
		}
		return g.over(r, g.Only+" not to be had")
	}
	if g.target == nil {
		ok, err := g.prowl.step(ctx, r)
		if !ok {
			return g.over(r, "no prey found")
		}
		return agent.Running, err
	}
	return agent.Running, g.chase(ctx, r)
}

func (g *Hunt) over(r *agent.Rival, why string) (agent.Status, error) {
	f := r.W.Fights
	g.Left = max(0, g.Turns-(g.start-r.W.Turns()))
	r.Logf("hunt: over (%s): %d turns, %d probes, %d attacks, %d kills, loot %d, fighters lost %d, %d left",
		why, g.start-r.W.Turns(), g.prowl.probes, f.Attacks, f.Kills, f.Loot, f.FightersLost, r.W.Fighters())
	return agent.Done, nil
}

// giveUp drops the target for the rest of the day.
func (g *Hunt) giveUp(r *agent.Rival, why string) {
	r.Logf("hunt: leaving %s: %s", g.target.Name, why)
	g.tried[g.target.Name] = true
	g.target = nil
}

// chase takes one step against the target: there, or one attack.
func (g *Hunt) chase(ctx context.Context, r *agent.Rival) error {
	w, t := r.W, g.target
	if g.pursuit.on() {
		return g.pursue(ctx, r)
	}
	if w.Here != t.Sector && g.fired != t.Sector && photonWorth(w, t) {
		return g.photon(ctx, r)
	}
	if w.Here != t.Sector {
		if w.Danger[t.Sector] && !w.Dared[t.Sector] {
			r.Logf("hunt: going in past the guards in %d", t.Sector)
			w.Dare(t.Sector)
		}
		d, err := r.Do(ctx, "move", map[string]any{"sector": t.Sector})
		switch {
		case err == nil:
			return nil
		case atEncounter(r) && w.Encounter.Kind == "":
			return g.fightGuards(ctx, r)
		case d != nil && (d.Reason == events.ReasonNoRoute || d.Reason == events.ReasonRefused):
			g.giveUp(r, "no way there")
			return nil
		}
		return err // a Ferrengi's hail and the like: the brain's reflexes answer it
	}
	s := w.Others[t.Name]
	if s == nil || s.Sector != w.Here {
		g.giveUp(r, "not here")
		return nil
	}
	t.Fighters, t.ShipType = s.Fighters, s.ShipType // what is here now
	have := w.Fighters() - knobs.K.HuntKeep
	if need := need(w, *t); g.rounds == 0 && have < need {
		g.giveUp(r, fmt.Sprintf("too strong up close: %d fighters, need %d, have %d", t.Fighters, need, have))
		return nil
	}
	if g.rounds >= knobs.K.HuntRounds || have <= 0 {
		g.giveUp(r, fmt.Sprintf("%d attacks and still flying", g.rounds))
		return nil
	}
	if !g.contact {
		// For the season's report: how long finding a ship took.
		g.contact = true
		r.Logf("hunt: contact with %s in %d after %d turns, %d probes", t.Name, w.Here, g.start-w.Turns(), g.prowl.probes)
	}
	kills, loot := w.Fights.Kills, w.Fights.Loot
	d, err := r.Do(ctx, "attack", map[string]any{"who": t.Name, "fighters": have})
	g.rounds++
	if w.Fights.Kills > kills {
		r.Logf("hunt: destroyed %s's %s in %d: loot %d; %d fighters left", t.Name, t.ShipType, w.Here, w.Fights.Loot-loot, w.Fighters())
		delete(w.Others, t.Name) // an escape pod now, elsewhere
		// A rich trader's pod is worth finding: it costs the trader
		// about half its experience more (leader.go). The prowl looks
		// on; any other is done with for today.
		if t.Pod || !podWorth(w, world.Prey{Name: t.Name, Experience: t.Experience * 9 / 10, Contender: t.Contender}) {
			g.tried[t.Name] = true
		} else {
			r.Logf("hunt: looking for %s's escape pod", t.Name)
		}
		g.target = nil
		return nil
	}
	if d != nil && d.Reason == events.ReasonNoTarget && g.rounds > 1 {
		// A ship that lives through an attack warps out to a
		// neighbouring sector (1.03d): follow it.
		g.rounds--
		g.pursuit.start(r, t)
		return nil
	}
	if d != nil && d.Reason == events.ReasonNoTarget {
		g.giveUp(r, "no ship of theirs to attack")
		return nil
	}
	if err != nil {
		return err
	}
	c := w.LastCombat
	if c == nil {
		return nil
	}
	r.Logf("hunt: attack %d on %s in %d: sent %v lost %d killed %v enemy left %v", g.rounds, t.Name, w.Here, deref(c.Sent), c.Lost, deref(c.Killed), deref(c.EnemyLeft))
	mine := w.Fighters()
	if c.Left != nil {
		mine = *c.Left
	}
	if c.Killed != nil && *c.Killed > 0 {
		// Fighters died, so the shields that absorb first are gone: a
		// StarMaster's 1,000 assumed after the first attack had a
		// pirate break off a thief it was beating.
		t.Bare = true
	}
	if c.EnemyLeft != nil {
		t.Fighters = *c.EnemyLeft
		// Losing: what the ship has left (and its shields, which are
		// never shown) needs more than the hunter can still send.
		if need := need(w, *t); mine-knobs.K.HuntKeep < need {
			g.giveUp(r, fmt.Sprintf("not winning: %d fighters left against %d", mine, *c.EnemyLeft))
		}
	}
	return nil
}

// fightGuards answers the encounter that stopped the ship: guards it
// clearly outnumbers are fought until they are gone, else it retreats
// (and leaves the target, if they guard it).
func (g *Hunt) fightGuards(ctx context.Context, r *agent.Rival) error {
	w, e := r.W, r.W.Encounter
	guards, sector := 0, w.Here
	if e.Fighters != nil {
		guards = *e.Fighters
	}
	if e.Sector != nil {
		sector = *e.Sector
	}
	want := guardNeed(guards)
	if e.Fighters == nil || w.Fighters()-knobs.K.HuntKeep < want || w.Mined(sector) {
		r.Logf("hunt: %d guards of %s in %d: retreating (need %d, have %d)", guards, e.Who, sector, want, w.Fighters())
		if g.target != nil && sector == g.target.Sector {
			w.Walled++
			g.giveUp(r, "guarded")
		}
		_, err := r.Do(ctx, "retreat", nil)
		return err
	}
	r.Logf("hunt: fighting %d guards of %s in %d", guards, e.Who, sector)
	w.Dare(sector)
	for i := 0; i < knobs.K.HuntRounds && atEncounter(r); i++ {
		if _, err := r.Do(ctx, "attack", map[string]any{"fighters": w.Fighters() - knobs.K.HuntKeep}); err != nil {
			return err
		}
		if c := w.LastCombat; c != nil {
			r.Logf("hunt: guards in %d: sent %v lost %d killed %v left %v", sector, deref(c.Sent), c.Lost, deref(c.Killed), deref(c.EnemyLeft))
		}
	}
	if atEncounter(r) {
		_, err := r.Do(ctx, "retreat", nil)
		return err
	}
	return nil
}

// pickTarget is the ship most worth attacking that the rival can beat,
// nil if none; only, if set, is the one trader to consider. With none
// to beat, arm names the best one it could beat after a same-day
// trip to buy fighters (arm.go), "" if none.
func pickTarget(r *agent.Rival, tried map[string]bool, only string) (target *world.Prey, arm string) {
	w := r.W
	dist := w.Dist()
	have := w.Fighters() - knobs.K.HuntKeep
	var best *world.Prey
	bestScore, armScore := 0, 0
	for _, t := range w.Prey(knobs.K.HuntAge) {
		if tried[t.Name] || only != "" && t.Name != only || !huntable(w, t) || t.Rested && t.Grudge == 0 && !t.Contender && !t.Pod {
			continue
		}
		need := needAll(w, t)
		if have < need {
			if _, ok := w.Guards[t.Sector]; ok && have >= need-guardNeed(w.Guards[t.Sector].Count) {
				w.Walled++ // the guards, not the ship, keep it out
			}
			why := "not arming today: "
			trip, no := armTrip(w, r.P, t)
			if no == "" {
				why = fmt.Sprintf("worth arming today: a %d-turn trip", trip)
				if sc := preyScore(w, t); arm == "" || sc > armScore {
					arm, armScore = t.Name, sc
				}
			}
			r.Logf("hunt: %s in %d too strong: %d fighters (%s), need %d, have %d; %s%s", t.Name, t.Sector, t.Fighters, t.ShipType, need, have, why, no)
			tried[t.Name] = true
			continue
		}
		sc := preyScore(w, t)
		d, ok := dist[t.Sector]
		if !ok {
			d = 20
		}
		sc -= 2 * d
		if best == nil || sc > bestScore {
			tt := t
			best, bestScore = &tt, sc
		}
	}
	if best != nil {
		r.Logf("hunt: after %s in %d (%s, %d fighters seen %d days ago, grudge %d, experience %d); need %d, have %d",
			best.Name, best.Sector, best.ShipType, best.Fighters, best.Age, best.Grudge, best.Experience, need(w, *best), have)
	}
	return best, arm
}

// huntable says whether a ship is fair game where it is.
func huntable(w *world.World, t world.Prey) bool {
	s := t.Sector
	switch {
	case w.FedSpace(s), s == w.StarDock():
		return false
	case w.Pod(t.ShipType) && !podWorth(w, t):
		return false
	case w.MinesIn(s)*knobs.K.MineHit >= max(w.Shields(), 1), w.Avoids[s] && !w.Danger[s]:
		// More mines than its shields take, or where the rival's ship
		// died. A mine or two alone mustn't make a ship unhuntable.
		return false
	}
	return true
}

// preyScore is how much a ship is worth going after, wherever it is:
// a grudge, then signs of wealth (evil, holds) and its experience,
// itself loot: a kill pays the killer a quarter to a half of it, up to
// the game's cap.
func preyScore(w *world.World, t world.Prey) int {
	sc := 100 + t.Grudge*knobs.K.HuntGrudge + min(max(t.Experience, 0), maxExperience)/100
	sc += evilBonus(w, t.Name) + leaderScore(t)
	if c, ok := w.ShipClass(t.ShipType); ok {
		sc += min(c.MaxHolds, 100) / 2 // a hauler: a trader's credits ride in it
	}
	return sc
}

// need is the fighters to take against a ship in the rival's own ship.
func need(w *world.World, t world.Prey) int {
	mine := 1.0
	if c, ok := CurrentShip(w); ok && c.OffensiveOdds > 0 {
		mine = c.OffensiveOdds
	}
	return needAt(w, t, mine)
}

// needAt is the fighters to take against a ship from a ship with
// offensive odds mine: its defence over mine, with HuntMargin.
func needAt(w *world.World, t world.Prey, mine float64) int {
	odds, shields := 1.0, 500.0
	if c, ok := w.ShipClass(t.ShipType); ok {
		odds, shields = c.OffensiveOdds, float64(c.MaxShields)
	}
	if t.Bare {
		shields = 0
	}
	return int((float64(t.Fighters)*odds + shields) / mine * float64(knobs.K.HuntMargin) / 10)
}

// guardNeed is the fighters to take against guards: they fight hard
// (30 sent against 15 guards lost 29).
func guardNeed(guards int) int { return guards * knobs.K.GuardMargin / 10 }

// atEncounter says whether the game waits at an encounter.
func atEncounter(r *agent.Rival) bool {
	e := r.W.Encounter
	return e != nil && e.Seq == r.D.Seq && !r.D.Exited()
}

func deref[T any](p *T) any {
	if p == nil {
		return "?"
	}
	return *p
}

// maxExperience is the most experience a trader keeps (the game's cap,
// victory.MaxExperience).
const maxExperience = 32_000
