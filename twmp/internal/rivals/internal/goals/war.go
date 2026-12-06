package goals

import (
	"strings"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// A hunter judges ships by two things: what they earn (score, as a
// merchant does) and what they hit with. Each is taken as a share of
// the best in the catalogue, and the two are blended by the persona's
// Trade and Raid: a Raid-10 pirate goes for the warship, a Raid-5
// raider for one that still trades well.

// war is a ship's striking power: the fighters one attack sends (no
// more than a hunter expects to carry, knobs.K.WarFighters) times its
// offensive odds, times its moves a day, which is how much ground it
// covers looking for prey.
func war(s events.ShipSpec) int {
	punch := min(s.FightersPerAttack, s.MaxFighters, knobs.K.WarFighters)
	return int(float64(punch) * s.OffensiveOdds * float64(s.MovesPerDay))
}

// shipScore is what a ship is worth to this rival. A merchant's is
// score alone, so merchants choose as they always have.
func shipScore(w *world.World, p agent.Persona, s events.ShipSpec) int {
	if Builder(p) && !p.Hunts() {
		return builderScore(s)
	}
	if !p.Hunts() {
		return score(s)
	}
	bestEarn, bestWar := 1, 1
	for _, n := range sortedShips(w) {
		bestEarn = max(bestEarn, score(w.Ships[n]))
		bestWar = max(bestWar, photonWar(w, w.Ships[n]))
	}
	earn := score(s) * 1000 / bestEarn
	fight := photonWar(w, s) * 1000 / bestWar
	return (p.Trade*earn + p.Raid*fight) / max(1, p.Trade+p.Raid)
}

// arming is a hunter's shopping once it flies the ship it wants: a
// share of its spare credits that grows with Raid goes to fighters, up
// to the army its quarry needs (wantArmy) as far as the ship carries,
// and what fighters leave of it (at least a quarter, unless the quarry
// was seen today) to shields, which soak a guard's or a mine's
// first hits. The rest is saved, as a merchant does.
func arming(w *world.World, p agent.Persona, out map[string]int, spare int64, price func(string) int64) map[string]int {
	lim := w.Status.ShipLimits
	budget := spare * int64(p.Raid) / 10
	army := lim.Fighters
	if c, ok := CurrentShip(w); ok {
		army = min(army, wantArmy(w, p, c))
	} else {
		army = min(army, armyFloor(p))
	}
	// Fighters get three quarters of the budget, and all of it for a
	// quarry seen today: a same-day arming trip (arm.go) that comes
	// back a few hundred short (seen: 3,789 of 4,121) is wasted.
	fbudget := budget * 3 / 4
	if t, ok := quarry(w); ok && t.Age == 0 {
		fbudget = budget
	}
	// Fighters already wanted for defence (Shopping) count toward the
	// army: the same fighters serve both.
	if f := w.Status.Fighters; f != nil && army > *f+out["fighters"] {
		n := int(min(int64(army-*f-out["fighters"]), fbudget/price("fighters")))
		if n >= knobs.K.MinBuy {
			out["fighters"] += n
			budget -= int64(n) * price("fighters")
		}
	}
	if sh := w.Status.Shields; sh != nil && lim.Shields > *sh+out["shields"] {
		n := int(min(int64(lim.Shields-*sh), budget/price("shields"))) + out["shields"]
		if n >= knobs.K.MinBuy {
			out["shields"] = min(n, lim.Shields-*sh)
		}
	}
	return out
}

// The army is sized to the prey. A flat cap left a pirate with 2,500
// fighters and millions unspent facing a thief whose 2,000 fighters
// and 1,000 shields need about 4,100 from a StarMaster: it judged the
// thief too strong every time it found it. Fighters cost about 200
// and are worth 100 in a fight's aftermath, so the hunter buys what
// its best known prey needs, not the ship's limit.

// armyFloor is the army of a hunter that knows no prey worth more:
// knobs.K.HuntArmy at Raid 10, less in proportion (enough for a
// merchant's ship twice over).
func armyFloor(p agent.Persona) int { return knobs.K.HuntArmy * p.Raid / 10 }

// quarry is the ship the hunter would most like to take among those
// it has seen in the last ThreatDays (its own sightings only: fog of
// war), wherever they are now: what it arms and chooses its ship for.
// Pods and rested victims without a grudge don't count.
func quarry(w *world.World) (world.Prey, bool) {
	var best world.Prey
	bs, found := 0, false
	for _, t := range w.Prey(knobs.K.ThreatDays) {
		if strings.Contains(t.ShipType, "Escape Pod") || t.Rested && t.Grudge == 0 {
			continue
		}
		if sc := preyScore(w, t); !found || sc > bs {
			best, bs, found = t, sc, true
		}
	}
	return best, found
}

// armyFor is the fighters a hunter in a ship of class s takes to
// destroy t: the ship's defence over s's odds (needAt), the guards
// last seen in its sector unless s fires photons in this game (they
// put guards out of action, not the ship's own fighters), and the
// fighters it never sends.
func armyFor(w *world.World, t world.Prey, s events.ShipSpec) int {
	mine := s.OffensiveOdds
	if mine <= 0 {
		mine = 1
	}
	n := needAt(w, t, mine) + knobs.K.HuntKeep
	if g, ok := w.Guards[t.Sector]; ok && !(s.PhotonMissiles && w.PhotonsOn() && !world.Trickle(g.Count)) {
		n += guardNeed(g.Count)
	}
	return n
}

// wantArmy is the army a hunter wants aboard a ship of class s: what
// its quarry needs, or the floor if that is less or it knows none.
func wantArmy(w *world.World, p agent.Persona, s events.ShipSpec) int {
	army := armyFloor(p)
	if t, ok := quarry(w); ok {
		army = max(army, armyFor(w, t, s))
	}
	return army
}

// shortOfQuarry marks down a hunter's ship that can't carry the army
// its quarry needs, by Boldness fifths of the share it can't carry: a
// pirate (Boldness 9) wants the prey more than a ship that trades
// well, and leaves a StarMaster (5,000 fighters) for a BattleShip
// (10,000, odds 1.6) when its quarry sits behind 2,000 guards; a
// timid raider hardly does. Never below a tenth, so ships still rank.
func shortOfQuarry(w *world.World, p agent.Persona, s events.ShipSpec, sc int) int {
	want := wantArmy(w, p, s)
	if want <= s.MaxFighters {
		return sc
	}
	short := want - s.MaxFighters
	return max(sc/10, sc*(5*want-p.Boldness*short)/(5*want))
}

// Armed says whether a hunter carries enough fighters to go hunting.
func Armed(w *world.World) bool { return w.Fighters() >= knobs.K.HuntFrom }

// HuntTurns is the share of the day's turns a hunter spends hunting:
// knobs.K.HuntPerRaid percent for each point of Raid.
func HuntTurns(w *world.World, p agent.Persona) int {
	if w.TurnsAtLogin == nil {
		return 0
	}
	return *w.TurnsAtLogin * min(90, p.Raid*knobs.K.HuntPerRaid) / 100
}
