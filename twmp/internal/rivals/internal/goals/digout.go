package goals

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// Digging a leader out of its citadel. A ship asleep in a citadel is in
// no sector display and can't be attacked (bots.md, "Sleeping in the
// citadel"); but anyone landed on the planet may evict it (docs/events.md
// `evict`), and it is then in the sector, where it can. Below level 2
// anyone lands; from level 2 the planet's fighters must be destroyed
// first, which plunder.go's fight does; at level 3 the quasar cannon
// fires as the raider enters the sector and again as it lands. Which
// planet the leader sleeps in, fog of war only shows by landing (the
// owner) or by where its ship was last seen (it parks or sleeps beside
// its work).

// DigOut raids the leader's planet, evicts whoever sleeps there, and
// hunts the leader in the sector for the rest of Turns.
type DigOut struct {
	Who   string
	Turns int

	start int
	raid  *Plunder
	hunt  *Hunt
	look  bool
	// The evicted ship stays where it was blasted off while the rival
	// plays (players take turns): a hunt that ends to arm for it
	// shops (arm.go) and comes back once.
	shop     *Shop
	returned bool
	// resupply: the planet's fighters outlasted the first raid's (a
	// siege): shop and raid again, once.
	resupply bool
	before   int // the planet's fighters when the first raid set out, 0 if unknown
	killed   int // ships cannons had destroyed when it set out
}

func (*DigOut) Name() string { return "dig out" }

// WantDigOut is the contender worth digging out today and the planet it
// likely sleeps in: one not seen in space today (a hunt goes after
// that), not destroyed by the rival today, whose planet is known and
// in reach; "" if none.
func WantDigOut(w *world.World, p agent.Persona) (string, *world.Prize) {
	if !HuntsLeaders(p) || !Armed(w) || w.InPod() {
		return "", nil
	}
	today := w.Date.Format("2006-01-02")
	for _, n := range w.Contenders() {
		if s := w.Others[n]; s != nil && s.Date == today || w.Victims[n] == today {
			continue
		}
		if pr := leaderPlanet(w, n); pr != nil {
			return n, pr
		}
	}
	if !p.Hunts() {
		return "", nil
	}
	// No contender: a hunter digs out the trader worth most whose
	// planet it knows. From the second week rivals sleep in level 2
	// citadels, and a hunt finds nobody in space (seasons: 38 of 42
	// hunts after day 11 found nothing).
	best, bestExp, bestPr := "", knobs.K.PodFrom-1, (*world.Prize)(nil)
	for _, n := range slices.Sorted(maps.Keys(w.Standings)) {
		x := w.ExperienceOf(n)
		if x <= bestExp || w.Victims[n] == today {
			continue
		}
		if s := w.Others[n]; s != nil && s.Date == today {
			continue
		}
		if pr := leaderPlanet(w, n); pr != nil && (pr.Owner == n || namedFor(pr.Name, n)) {
			best, bestExp, bestPr = n, x, pr
		}
	}
	return best, bestPr
}

// leaderPlanet is the planet a trader most likely sleeps in: one of its
// own the rival landed on, the best citadel first (it sleeps only from
// level 2), else a planet of unknown owner where its ship was last
// seen; within DigTurns and not tried today. Nil if none.
func leaderPlanet(w *world.World, who string) *world.Prize {
	today := w.Date.Format("2006-01-02")
	seen := 0
	if st := w.Standings[who]; st != nil {
		seen = st.Seen
	}
	var best *world.Prize
	bestScore := 0
	for _, pr := range w.Prizes() {
		if pr.Tried == today || w.Unsafe(pr.Sector) {
			continue
		}
		sc := 0
		switch {
		case pr.Owner == who:
			sc = 100 + 10*pr.Citadel
		case pr.Owner == "" && namedFor(pr.Name, who):
			// Traders name planets after themselves ("Oro Prime"): a
			// name any sector display shows.
			sc = 70
		case pr.Owner == "" && pr.Sector == seen:
			sc = 50
		default:
			continue
		}
		t := turnsTo(w, pr.Sector)
		if t > knobs.K.DigTurns || t+knobs.K.BankTurns > w.Turns() {
			continue
		}
		if sc -= t; best == nil || sc > bestScore {
			best, bestScore = pr, sc
		}
	}
	return best
}

// namedFor says whether a planet's name carries a word of a trader's
// name (three letters or more), as traders name their planets.
func namedFor(planet, trader string) bool {
	words := strings.Fields(strings.ToLower(planet))
	for _, t := range strings.Fields(strings.ToLower(trader)) {
		if len(t) >= 3 && slices.Contains(words, t) {
			return true
		}
	}
	return false
}

// digHope is what stopping a leader is worth in credits: the
// experience a ship and pod kill takes from it (about 60%), at what
// experience costs to buy.
func digHope(w *world.World, who string) int64 {
	return int64(max(w.ExperienceOf(who), 0)) * 6 / 10 * expCost(w)
}

func (g *DigOut) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if g.start == 0 {
		g.start = w.Turns()
	}
	if g.shop != nil {
		st, err := g.shop.Step(ctx, r)
		if st != agent.Done {
			return st, err
		}
		g.shop = nil
		if g.raid != nil && !g.look {
			raid := &Plunder{Prize: g.raid.prize, Hope: g.raid.Hope, Evict: true, Siege: true, For: g.Who}
			pr := g.raid.prize
			if cost := planetCost(w, pr, false); !survives(w, pr) || !raid.worth(w, r.P, pr, cost) {
				// Rearmed short of what the planet costs: in seasons a
				// dig-out went back with 50 fighters.
				r.Logf("dig out: rearmed to %d fighters, short of %s's %d expected cost: giving up", w.Fighters(), pr.Name, cost)
				return agent.Done, err
			}
			r.Logf("dig out: back to %s with %d fighters (%d of the planet's left)", pr.Name, w.Fighters(), pr.Fighters)
			g.raid = raid
			return agent.Running, err
		}
		if !ArmedFor(w, g.Who) {
			r.Logf("dig out: could not arm for %s: %d fighters aboard", g.Who, w.Fighters())
			return agent.Done, err
		}
		g.hunt = ReturnHunt(w, g.hunt)
		return agent.Running, err
	}
	if g.hunt != nil {
		st, err := g.hunt.Step(ctx, r)
		today := w.Date.Format("2006-01-02")
		if s := w.Others[g.Who]; st == agent.Done && !g.returned && s != nil && s.Date == today && w.Victims[g.Who] != today {
			// Too strong for what is left after the planet's fighters:
			// it stays where it was blasted off, so arm and come back.
			g.hunt.ArmFor = g.Who
			g.returned, g.shop = true, &Shop{}
			return agent.Running, err
		}
		return st, err
	}
	if g.raid == nil {
		pr := leaderPlanet(w, g.Who)
		if pr == nil {
			return agent.Done, nil
		}
		g.raid = &Plunder{Prize: pr, Hope: digHope(w, g.Who), Evict: true, Siege: true, For: g.Who}
		g.before, g.killed = pr.Fighters, w.Estate.Plunder.Killed
		r.Logf("dig out: %s likely sleeps on %s in %d (owner %q, citadel %d, %d fighters, %d shields): worth %d",
			g.Who, pr.Name, pr.Sector, pr.Owner, pr.Citadel, pr.Fighters, pr.Shields, g.raid.Hope)
	}
	if !g.look {
		st, err := g.raid.Step(ctx, r)
		if st != agent.Done {
			return st, err
		}
		if w.InPod() || w.Estate.Plunder.Killed > g.killed {
			r.Logf("dig out: lost the ship at %s", g.raid.prize.Name)
			return agent.Done, err
		}
		if pr := g.raid.prize; !g.raid.Evicted && !g.resupply && g.raid.rounds > 0 && pr.Fighters > 0 && (g.before == 0 || pr.Fighters < g.before) {
			// The siege thinned them: refill and finish today, while the
			// leader still sleeps there.
			g.resupply, g.shop = true, &Shop{}
			r.Logf("dig out: %s has %d of %d fighters left: rearming", pr.Name, pr.Fighters, g.before)
			return agent.Running, err
		}
		g.look = true
		if !g.raid.Evicted {
			r.Logf("dig out: nobody evicted from %s", g.raid.prize.Name)
			if s := w.Others[g.Who]; s == nil || s.Sector != w.Here {
				return agent.Done, err
			}
		}
		// The evicted ship is in the sector: the display shows it.
		if _, err := r.Do(ctx, "look", nil); err != nil {
			return agent.Done, err
		}
	}
	used := g.start - w.Turns()
	g.hunt = &Hunt{Only: g.Who, Turns: max(g.Turns-used, 10)}
	r.Logf("dig out: hunting %s in %d", g.Who, w.Here)
	return agent.Running, nil
}

// digArmy is the fighters a hunter in a ship of class s takes to dig a
// contender out of the planet it sleeps in, as last seen: the planet's
// fighters and shields over s's odds with PlanetMargin, plus the
// quarter plunder.go keeps back and the ship's own fight after; 0 for
// none known.
func digArmy(w *world.World, p agent.Persona, s events.ShipSpec) int {
	if !HuntsLeaders(p) {
		return 0
	}
	odds := max(s.OffensiveOdds, 1)
	army := 0
	for _, n := range w.Contenders() {
		pr := leaderPlanet(w, n)
		if pr == nil || !pr.Known {
			continue
		}
		loss := (float64(pr.Fighters)*float64(knobs.K.PlanetLoss)/10 + float64(pr.Shields)*float64(knobs.K.ShieldLoss)) / odds
		// The quasar cannon's and military reaction's strike first, in
		// fighters, whatever the odds (fortress.go): a cannon once seen,
		// as the planet scanner's look settles one not yet seen
		// (plunder.go), rather than a fleet bought against a guess.
		if pr.Looked != "" || pr.Cannon {
			loss += float64(cannonHit(w, pr))
		}
		loss += float64(reactHit(pr))
		// Then the evicted ship, as last seen.
		ship := knobs.K.HuntArmy / 2
		if t, ok := lastSeen(w, n); ok {
			ship = needAt(w, t, odds)
		}
		army = max(army, int(loss)*knobs.K.PlanetMargin/10*4/3+knobs.K.HuntKeep+ship)
	}
	return army
}

// lastSeen is a trader's ship as last seen, however long ago.
func lastSeen(w *world.World, name string) (world.Prey, bool) {
	for _, t := range w.Prey(1 << 20) {
		if t.Name == name && !t.Pod {
			return t, true
		}
	}
	return world.Prey{}, false
}
