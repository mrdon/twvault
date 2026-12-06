package goals

import (
	"context"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// The photon play (probed in 1.03d): from the sector next door, fire a
// photon missile into the target's sector, then go straight in past
// its guards (out of action for the wave) and attack the ship. Only
// worth a missile (40,000) where the guards would cost more fighters
// than the hunter can spare, and on a trader that looks rich.

// photonWorth says whether to spend a photon on the target: the hunter
// has one, the target is guarded by more than a flag, and looks worth
// PhotonFrom (by its experience: rankings hint at who traded most).
func photonWorth(w *world.World, t *world.Prey) bool {
	if !CarriesPhotons(w) || w.Photons <= 0 {
		return false
	}
	g, ok := w.Guards[t.Sector]
	if !ok || world.Trickle(g.Count) {
		return false
	}
	have := w.Fighters() - knobs.K.HuntKeep - need(w, *t)
	return guardNeed(g.Count) > have/2 && (t.Grudge > 0 || t.Experience*100 >= knobs.K.PhotonFrom)
}

// photon takes one step of the play: to the sector next door, then
// the missile. It then dares the target's sector, so the chase moves in.
func (g *Hunt) photon(ctx context.Context, r *agent.Rival) error {
	w, t := r.W, g.target
	from := w.Approach(t.Sector)
	if from == 0 {
		g.fired = t.Sector // no way to fire: go in as before
		return nil
	}
	if w.Here != from {
		d, err := r.Do(ctx, "move", map[string]any{"sector": from})
		if d != nil && !d.OK && agent.NoRoute(err) {
			g.fired = t.Sector
			return nil
		}
		return err
	}
	g.fired = t.Sector
	if _, err := r.Do(ctx, "photon", map[string]any{"sector": t.Sector}); err != nil {
		r.Logf("hunt: photon into %d: %v", t.Sector, err)
		return nil
	}
	r.Logf("hunt: photon fired into %d, %d guards out for the wave; going in after %s", t.Sector, w.Guards[t.Sector].Count, t.Name)
	w.Dare(t.Sector)
	return nil
}

// bubbleLook is a bubble sector to look in, not looked at today and
// reachable, picked by the rival's seeded source, or 0. A hunter who
// knows the map looks where ships hide: one in Explore*7 percent of
// looks (a careful map-reader more, a brawler less).
func bubbleLook(r *agent.Rival, looked map[int]bool) int {
	w := r.W
	if r.Rand.IntN(100) >= r.P.Explore*7 {
		return 0
	}
	dist := w.Dist()
	var pick []int
	for _, s := range w.BubbleSectors() {
		if _, ok := dist[s]; ok && !looked[s] && s != w.Here {
			pick = append(pick, s)
		}
	}
	if len(pick) == 0 {
		return 0
	}
	s := pick[r.Rand.IntN(len(pick))]
	r.Logf("hunt: looking in the bubble at %d", s)
	return s
}

// probeMax is the most ether probes a ship holds in 1.03d: 25, in a
// Merchant Cruiser and a Scout Marauder alike ("Your ship can only
// carry 25 probes"; SHIPSTAT.DAT has no field for it). Measured in the
// rival lab, December 2026.
const probeMax = 25

// huntProbes is the ether probes a hunter carries and sends a day:
// HuntProbes by Raid, twice as many in a ship with no long range
// scanner (a Missile Frigate), which finds ships only by probe or by
// going there; at most what a ship holds, and what ProbeSpend of its
// wealth buys. A probe costs no turns and shows every sector on its
// way, so a hunter looks with probes, not moves. Seasons (December
// 2026): with a baron or merchants 20 a day found no more ships than
// 10, for about 230,000 more a season; in the five-rival table they
// found more (3.2 contacts a season, not 2.0) and a pirate ended with
// about 8,000 experience, not 5,200.
func huntProbes(w *world.World, p agent.Persona) int {
	n := knobs.K.HuntProbes * p.Raid / 10
	if c, ok := CurrentShip(w); ok && !c.LongRangeScan {
		n *= 2
	}
	if price := Price(w, "ether_probes"); price > 0 {
		spend := int64(knobs.K.ProbeSpend)
		if len(w.Contenders()) > 0 {
			spend *= leaderProbeSpend
		}
		n = min(n, int(w.Wealth()*spend/1000/price))
	}
	return max(0, min(n, probeMax))
}

// stale is where a trader was seen in the last ThreatDays and not
// looked at today, or 0: traders work one pair for days, so a ship is
// often back where it was seen (10 of 14 kills measured were at a port
// of the victim's own pair). Evil traders first (no login tax: their
// cash rides aboard; HuntEvil), then the nearest. Fog of war: only the
// hunter's own sightings.
func stale(r *agent.Rival, looked map[int]bool, dist map[int]int) int {
	w := r.W
	best, bs, who := 0, 0, ""
	for _, name := range w.OthersByName() {
		s := w.Others[name]
		d, ok := dist[s.Sector]
		age := w.Age(s.Date)
		if !ok || looked[s.Sector] || age < 1 || age > knobs.K.ThreatDays || w.FedSpace(s.Sector) || s.Sector == w.StarDock() {
			continue
		}
		sc := evilBonus(w, name) - 2*d
		if w.Contender(name) {
			sc += knobs.K.LeaderHunt // the race's leader first
		}
		if best == 0 || sc > bs {
			best, bs, who = s.Sector, sc, name
		}
	}
	if best != 0 {
		r.Logf("hunt: looking where %s was seen lately: %d", who, best)
	}
	return best
}

// evilBonus is what a trader's negative alignment (in today's rankings)
// adds to it as a target: below 0 a trader pays no login tax in 1.03d,
// so thieves carry their cash aboard. Hunting them is the game's own
// check on the evil path.
func evilBonus(w *world.World, name string) int {
	r, ok := w.Ranks[name]
	if !ok || r.Alignment == nil || *r.Alignment >= 0 {
		return 0
	}
	return knobs.K.HuntEvil
}
