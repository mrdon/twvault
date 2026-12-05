package goals

import (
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
// share of its spare credits that grows with Raid goes to fighters,
// up to an army of knobs.K.HuntArmy at Raid 10 and less in proportion
// (enough for a merchant's ship twice over: fighters cost about 180
// each and earn nothing unspent), and a quarter of it to shields,
// which soak a guard's or a mine's first hits. The rest is saved, as a
// merchant does.
func arming(w *world.World, p agent.Persona, out map[string]int, spare int64, price func(string) int64) map[string]int {
	lim := w.Status.ShipLimits
	budget := spare * int64(p.Raid) / 10
	army := min(lim.Fighters, knobs.K.HuntArmy*p.Raid/10)
	// Fighters already wanted for defence (Shopping) count toward the
	// army: the same fighters serve both.
	if f := w.Status.Fighters; f != nil && army > *f+out["fighters"] {
		n := int(min(int64(army-*f-out["fighters"]), budget*3/4/price("fighters")))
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
