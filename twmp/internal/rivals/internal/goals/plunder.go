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
// may) and, if its persona keeps what it takes (PlanetClaim) and the
// claim would hold (holdable), claims the planet; otherwise it leaves
// it to its owner to fill again.

// RaidsPlanets says whether a persona raids other traders' planets.
func RaidsPlanets(p agent.Persona) bool {
	return knobs.K.PlanetTrips > 0 && p.Raid >= knobs.K.PlanetRaidFrom
}

// keepsPlanets says whether a raider claims the planets it takes.
func keepsPlanets(p agent.Persona) bool { return p.Build+p.Defend >= knobs.K.PlanetClaim }

// holdable says whether a planet claimed now stays claimed: below a
// level 2 citadel anyone lands and claims it back, and its maker does
// whenever it comes to work it; from level 2 the planet's fighters (it
// makes about one a day per 30,000 colonists) stop everyone but the
// owner. So it holds at level 2, or when level 2 finishes within
// claimLead days, before the maker is likely back. In seasons a warlord
// claimed planets without citadels that their makers took back within
// days, back and forth (28 claims in one table), and kept only those
// whose level 2 finished while it owned them.
func holdable(pr *world.Prize) bool {
	return pr.Citadel >= 2 || pr.Citadel == 1 && pr.BuildDays > 0 && pr.BuildDays <= claimLead
}

// claimLead is how many days off a level 2 citadel may be for a claim
// to hold.
const claimLead = 1

// l2Left is the days left on pr's level 2, as projected from its last
// display, when it was seen building level 2.
func l2Left(w *world.World, pr *world.Prize) (int, bool) {
	if !pr.Known || pr.Citadel != 1 || pr.BuildDays <= 0 || pr.Seen == "" {
		return 0, false
	}
	return pr.BuildDays - w.Age(pr.Seen), true
}

// mayHold says whether a planet may be holdable by the time the rival
// gets there: one not seen lately, or seen with a citadel (level 1
// builds level 2 in about four days).
func mayHold(w *world.World, pr *world.Prize) bool {
	return !pr.Known || pr.Seen == "" || w.Age(pr.Seen) >= 3*knobs.K.PlanetRetry || pr.Citadel >= 1
}

// planetCost is the fighters the rival expects to lose taking pr, as it
// last saw its defences, in the ship it flies: the cannon's and the
// military reaction's strike as it comes in (fortress.go; what the ship's
// shields don't take), then the fight. in: it is in the sector already.
func planetCost(w *world.World, pr *world.Prize, in bool) int {
	return max(0, strikeHit(w, pr, in)-w.Shields()) + fightCost(w, pr, false)
}

// canLook says whether the rival can read a planet's defences from
// inside its sector before landing: its ship carries a planet scanner
// (docs/events.md `planet_scan`).
func canLook(w *world.World) bool {
	g := w.Status.Gear
	return g != nil && g.PlanetScanner && !w.InPod()
}

// lookFirst says whether the rival should look at pr from inside its
// sector before landing: it can, and hasn't today.
func lookFirst(w *world.World, pr *world.Prize) bool {
	return canLook(w) && pr.Looked != w.Date.Format("2006-01-02")
}

// lookCost is what pr is expected to cost as far as the rival knows
// before it looks: the fight, and a cannon only if one was seen (a look
// from inside the sector judges the rest).
func lookCost(w *world.World, pr *world.Prize) int {
	cost := fightCost(w, pr, false)
	if pr.Looked != "" && mayCannon(w, pr) || pr.Cannon {
		cost += max(0, strikeHit(w, pr, false)-w.Shields())
	}
	return cost
}

// fightCost is the fighters the rival expects to lose fighting pr's
// shields and the fighters left to defend it: those its military
// reaction sends are gone by then, unless a photon silences it. struck:
// at the encounter, whose count is what is left.
func fightCost(w *world.World, pr *world.Prize, struck bool) int {
	odds := 1.0
	if c, ok := CurrentShip(w); ok && c.OffensiveOdds > 0 {
		odds = c.OffensiveOdds
	}
	figs := pr.Fighters
	if !struck && !photonReady(w) {
		figs -= pr.Fighters * pr.Military / 100
	}
	n := float64(figs)*float64(knobs.K.PlanetLoss)/10/odds + float64(pr.Shields)*float64(knobs.K.ShieldLoss)/odds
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
// planet too, at least the unseen hope, while it may hold it (mayHold).
func planetHope(w *world.World, p agent.Persona, pr *world.Prize) int64 {
	unseen := int64(knobs.K.PlanetHope) * int64(max(p.Boldness, 1)) / 5
	hope := unseen
	if pr.Known && pr.Seen != "" && w.Age(pr.Seen) < 3*knobs.K.PlanetRetry {
		hope = 0
		if pr.Citadel > 0 {
			hope = pr.Treasury
		}
	}
	if keepsPlanets(p) && mayHold(w, pr) {
		hope = max(hope, unseen)
	}
	return hope
}

// takeable says whether the rival would fight pr's defences as it last
// saw them: it has the fighters, with the margin, and they are worth
// less than the hope. A planet with none is always worth a look.
// One it will look at first need only survive the sector's shot.
func takeable(w *world.World, p agent.Persona, pr *world.Prize) bool {
	if lookFirst(w, pr) {
		return outlasts(w, enterHit(w, pr)) && worthCost(w, p, pr, lookCost(w, pr))
	}
	return survives(w, pr) && worthCost(w, p, pr, planetCost(w, pr, false))
}

// worthCost says whether losing cost fighters is worth pr: it has
// them, with the margin, and they are worth less than the hope.
func worthCost(w *world.World, p agent.Persona, pr *world.Prize, cost int) bool {
	if planetHope(w, p, pr) <= 0 {
		return false // seen lately, with nothing to take
	}
	if cost == 0 {
		return true
	}
	price := Price(w, "fighters")
	return cost*knobs.K.PlanetMargin/10 <= raidSpare(w) && int64(cost)*price <= planetHope(w, p, pr)
}

// PickPrize is the planet to raid next: of those seen, not tried in
// PlanetRetry days, in reach and judged takeable, the one with the most
// hoped for per turn of travel; nil for none. A raider that keeps what
// it takes times its claims: a planet seen building level 2 it visits
// the day the level is due (holdable), first and whenever it last
// tried it, and not before unless its treasury is worth a trip.
func PickPrize(w *world.World, p agent.Persona) *world.Prize {
	var best *world.Prize
	var bestScore int64
	for _, pr := range w.Prizes() {
		left, building := l2Left(w, pr)
		ripe := keepsPlanets(p) && building && left >= 0 && left <= claimLead
		if !ripe && pr.Tried != "" && w.Age(pr.Tried) < knobs.K.PlanetRetry || w.Unsafe(pr.Sector) {
			continue
		}
		if keepsPlanets(p) && building && left > claimLead && pr.Treasury < int64(knobs.K.StashMin) {
			continue // its level 2 isn't near: back when it is, to claim it
		}
		t := turnsTo(w, pr.Sector)
		if t > knobs.K.PlanetTurns || t+knobs.K.BankTurns > w.Turns() || !takeable(w, p, pr) {
			continue
		}
		sc := planetHope(w, p, pr) / int64(t+5)
		if ripe {
			sc *= 4 // a planet's whole worth, today only
		}
		if best == nil || sc > bestScore {
			best, bestScore = pr, sc
		}
	}
	return best
}

// Plunder raids one planet: goes there, lands, fights its fighters if
// they stop it and they are worth fighting, then takes the treasury and
// claims the planet as the persona says, and lifts off.
type Plunder struct {
	// Prize, if set, is the planet to raid instead of PickPrize's;
	// Hope then what taking it is worth, in place of planetHope's
	// treasury. Evict blasts whoever sleeps in its citadel off into
	// the sector once landed (digout.go); Evicted says it did.
	Prize   *world.Prize
	Hope    int64
	Evict   bool
	Evicted bool
	// Siege lets a raid with a Hope of its own fight planet fighters it
	// can't finish today with what it carries, when one refill of the
	// ship would (digout.go comes back after shopping).
	Siege bool
	// For is the trader a dig-out raids for: a look that shows the
	// planet is another's ends it (it guessed the planet by its name or
	// where its ship was seen).
	For string

	prize           *world.Prize
	moves, lands    int
	rounds          int
	looted, claimed bool
	done            bool
	photoned        bool // a photon fired into its sector, or none to fire
	looked          bool // its planet scanner read the planet
	judged          bool // judged in the sector, before landing
}

// judge says whether the raid goes on, with the cannon and the fight
// together (fortress.go), for every raid: from outside the sector, the
// strike entering and landing (only the sector's shot if it will look
// first); in it, the landing's, once, after any look. In seasons the
// check ran only for dig-outs, and only for planets whose cannon was
// known: raiders took unseen planets for "citadel 0" and lost 8,116
// fighters and two ships to cannons. A photon fired silences both.
func (g *Plunder) judge(r *agent.Rival, in bool) (agent.Status, bool) {
	w, pr := r.W, g.prize
	if g.photoned || in && (g.judged || lookFirst(w, pr) && !g.looked) {
		return agent.Running, true
	}
	if in {
		g.judged = true
	}
	var hit, cost int
	switch {
	case in:
		hit, cost = strikeHit(w, pr, true), planetCost(w, pr, true)
	case lookFirst(w, pr):
		hit, cost = enterHit(w, pr), lookCost(w, pr)
	default:
		hit, cost = strikeHit(w, pr, false), planetCost(w, pr, false)
	}
	if !outlasts(w, hit) {
		// The cannon (and reaction) would destroy the ship before the
		// fight: even a dig-out with Hope of its own stays out.
		r.Logf("plunder: %s's cannon too strong: %d damage expected, %d fighters and %d shields aboard", pr.Name, hit, w.Fighters(), w.Shields())
		return agent.Done, false
	}
	if !g.worth(w, r.P, pr, cost) {
		// The fight is judged again at the encounter, but by then the
		// cannon has fired: in scenarios a pirate with 10,000 fighters
		// lost 4,700 to it and then found the 3,500 planet fighters too
		// many.
		r.Logf("plunder: %s too strong: %d fighters expected lost (cannon and fight) of my %d", pr.Name, cost, w.Fighters())
		return agent.Done, false
	}
	return agent.Running, true
}

func (*Plunder) Name() string { return "plunder" }

func (g *Plunder) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if g.prize == nil {
		if g.prize = g.Prize; g.prize == nil {
			g.prize = PickPrize(w, r.P)
		}
		if g.prize == nil {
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
	away := w.Here != g.prize.Sector && w.Landed() == nil
	if st, ok := g.judge(r, !away); !ok {
		return st, nil
	}
	if !away && !g.photoned && !g.looked && lookFirst(w, g.prize) {
		// In the sector, before landing: the planet scanner's list
		// shows the citadel, fighters and the cannon's landing level.
		g.looked = true
		_, err := r.Do(ctx, "planet_scan", nil)
		pr := g.prize
		r.Logf("plunder: looked at %s: owner %q, citadel %d, %d fighters, reaction %d%%, cannon %v at %d%% (%v)",
			pr.Name, pr.Owner, pr.Citadel, pr.Fighters, pr.Military, pr.Cannon && mayCannon(w, pr), pr.Atmos, err)
		if g.For != "" && pr.Owner != "" && pr.Owner != g.For {
			r.Logf("plunder: %s is %s's, not %s's", pr.Name, pr.Owner, g.For)
			return agent.Done, ignoreFailed(err)
		}
		return agent.Running, ignoreFailed(err)
	}
	if !g.photoned && cannonHit(w, g.prize) > 0 && photonReady(w) {
		// Silence the cannon and the reaction from next door first: a
		// missile carried in is set off by the cannon's shot.
		return agent.Running, g.photon(ctx, r)
	}
	blasted, killed := w.Estate.Plunder.Blasted, w.Estate.Plunder.Killed
	here, err := travel(ctx, r, g.prize.Sector)
	if b := w.Estate.Plunder.Blasted - blasted; b > 0 || w.Estate.Plunder.Killed > killed {
		r.Logf("plunder: a quasar cannon fired entering %d: took %d fighters (ship destroyed: %v)", w.Here, b, w.Estate.Plunder.Killed > killed)
	}
	if !here {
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
	blasted, killed = w.Estate.Plunder.Blasted, w.Estate.Plunder.Killed
	expect := landHit(w, g.prize)
	defer func() {
		if b := w.Estate.Plunder.Blasted - blasted; b > 0 || w.Estate.Plunder.Killed > killed {
			r.Logf("plunder: %s's quasar cannon took %d fighters (ship destroyed: %v); expected %d", g.prize.Name, b, w.Estate.Plunder.Killed > killed, expect)
		}
	}()
	args := map[string]any{"name": g.prize.Name}
	if g.prize.Number > 0 {
		args = map[string]any{"planet": g.prize.Number}
	}
	_, err = r.Do(ctx, "land", args)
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
	cost := fightCost(w, pr, true) // the cannon has fired by now
	spare := raidSpare(w)
	if !g.worth(w, r.P, pr, cost) || g.rounds >= knobs.K.HuntRounds {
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
	if g.Evict && !g.Evicted && pr.Citadel > 0 {
		g.Evict = false
		_, err := r.Do(ctx, "evict", nil)
		g.Evicted = err == nil
		r.Logf("plunder: evicting the sleepers on %s: %v", pr.Name, err)
		var f *agent.Failed
		if err != nil && !errors.As(err, &f) {
			return agent.Running, err // nobody asleep is no failure
		}
		return agent.Running, nil
	}
	if !g.claimed && keepsPlanets(r.P) && holdable(pr) {
		g.claimed = true
		owner := pr.Owner
		_, err := r.Do(ctx, "claim", nil)
		if err == nil {
			r.Logf("plunder: claimed %s in %d from %s (citadel %d, %d days to the next)", pr.Name, pr.Sector, owner, pr.Citadel, pr.BuildDays)
			if v := r.W.Landed(); v != nil {
				// Its fighters now hold it: a planet invaded has none
				// left, and its maker would land and claim it back.
				err = guard(ctx, r, v)
			}
		}
		return agent.Running, err
	}
	r.Logf("plunder: leaving %s to %s", pr.Name, pr.Owner)
	_, err := r.Do(ctx, "liftoff", nil)
	return agent.Done, err
}

// photon goes next door to the prize's sector and fires a photon
// missile into it; then the raid goes straight in (fortress.go).
func (g *Plunder) photon(ctx context.Context, r *agent.Rival) error {
	w, s := r.W, g.prize.Sector
	from := w.Approach(s)
	if from == 0 {
		g.photoned = true // no way to fire: judged without it
		return nil
	}
	if w.Here != from {
		if g.moves++; g.moves > 4 {
			g.photoned = true
			return nil
		}
		_, err := r.Do(ctx, "move", map[string]any{"sector": from})
		if agent.NoRoute(err) || unsafe(err) {
			g.photoned = true
			return nil
		}
		return err
	}
	g.photoned = true
	if _, err := r.Do(ctx, "photon", map[string]any{"sector": s}); err != nil {
		r.Logf("plunder: photon into %d: %v", s, err)
		return ignoreFailed(err)
	}
	r.Logf("plunder: photon fired into %d: %s's cannon silenced; going in", s, g.prize.Name)
	return nil
}

// worth says whether to fight pr's defences at the encounter, losing
// cost fighters (the cannon has fired): as worthCost judges them, or,
// with a Hope of its own (a leader to dig out), whenever the fighters
// with the margin are aboard.
func (g *Plunder) worth(w *world.World, p agent.Persona, pr *world.Prize, cost int) bool {
	if g.Hope <= 0 {
		return worthCost(w, p, pr, cost)
	}
	if int64(cost)*Price(w, "fighters") > g.Hope {
		return false
	}
	need, spare := cost*knobs.K.PlanetMargin/10, raidSpare(w)
	return need <= spare || g.Siege && spare >= siegeMin && need <= spare+maxFighters(w)*3/4
}

// siegeMin is the fewest fighters a siege round sends: fewer only feed
// the planet's.
const siegeMin = 500
