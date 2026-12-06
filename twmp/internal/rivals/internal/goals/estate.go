package goals

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// Planets, measured on the emulator (docs/events.md, `planet`): a
// Genesis torpedo costs 25,000 at the Emporium and gives 25 experience
// and 10 alignment; Terra's colonists are free, a hold each (1,000);
// on a class M planet a thousand colonists make a day 1/3 fuel ore,
// 1/7 organics or 1/13 equipment, and grow about 1% a day. A citadel's
// treasury pays 4% a night and is never taxed, where credits aboard pay
// 10% at each login and the bank holds 100,000. But until level 2 (the
// combat control computer) anyone can land, claim the planet and empty
// the treasury; from level 2 the planet's fighters stop them.
//
// So a planet is where a rich rival's money goes, and a builder's
// whole game: Genesis, colonists, citadel, treasury. Every rival makes
// one once rich (vault.go); a Build-minded one builds for its own sake,
// the rest only as far as keeps their money safe.

// Builder says whether building planets is the rival's own game.
func Builder(p agent.Persona) bool { return p.Build >= 6 }

// citadelNeed is what each level takes: colonists (thousands) on the
// planet, then fuel ore, organics and equipment on it (1.03d).
var citadelNeed = map[int][4]int{
	1: {500, 300, 200, 250},
	2: {1000, 200, 50, 250},
	3: {2000, 500, 250, 500},
	4: {3000, 1000, 1200, 1000},
	5: {3000, 300, 400, 1000},
}

// safeLevel is the citadel level the rival trusts with its money on
// planet pl. Below level 2 anyone may land and empty a treasury, and
// raiders do (goals/plunder.go); but the money's other place is aboard,
// where the login tax takes 10% every night for certain and a hunter
// takes it all with the ship. So level 1 holds it while the rival knows
// of no hunter or raider (hunted: a killer or invader in the news, an
// attack on it or a claim on its planet, armed strangers for the most
// careful) and none is near the planet (raiderNear) or shows a sign
// of raiding (raiderSign, vaultsafe.go); otherwise a rival
// that isn't reckless waits for level 2, whose fighters must be
// destroyed first (guard), and races the planet there (Exposed).
// Seasons before: merchants (level 1) lost half a week's profit to the
// tax waiting for level 1, barons (level 2 always) another four days.
func safeLevel(w *world.World, p agent.Persona, pl *world.Planet) int {
	if p.Caution() > 0 && (hunted(w, p) || raiderNear(w, pl) || raiderSign(w, pl) != "") {
		return 2
	}
	return 1
}

// maxPlanets is how many planets the rival wants: a second for a
// devoted builder, once the first is safe.
//
// A builder racing for planet bases (Racing) makes as many as the win
// asks for at once: each planet's citadel levels take 13 days or more
// of building one after another, so the last planet's Genesis sets the
// day the bases are done. Seasons before made the next only once every
// one it had was building, and the third came on day 9-13.
//
// In the ISS stage the planets are its income, and a class M planet
// fills up (crowded, colonize.go): a builder with the drive makes
// another once every planet it has is full, up to maxEstate.
func maxPlanets(w *world.World, p agent.Persona) int {
	n := 1
	if p.Build >= 8 && len(w.Estate.Planets) > 0 && w.Now(w.Estate.Planets[0]).Citadel >= 2 {
		n = 2
	}
	if Builder(p) && w.Ambition == string(agent.PlanetBases) {
		planets, _ := baseTarget(w)
		n = max(n, planets)
	}
	if starShipStage(p) && w.HasDrive() && len(w.Estate.Planets) >= n && len(w.Estate.Planets) < maxEstate {
		full := true
		for _, pl := range w.Estate.Planets {
			full = full && pl.Number > 0 && !roomy(w.Now(pl))
		}
		if full {
			n = len(w.Estate.Planets) + 1
		}
	}
	return n
}

// maxEstate is the most planets a builder makes.
const maxEstate = 4

// WantGenesis says whether to make a planet now.
func WantGenesis(w *world.World, p agent.Persona) bool {
	if len(w.Estate.Planets) >= maxPlanets(w, p) || w.StarDock() == 0 || w.InPod() {
		return false
	}
	return genesisFunds(w, p)
}

// genesisFunds says whether the rival is rich enough for another
// planet: a builder GenesisAt for each, its treasuries counted (once
// the first citadel holds its money, credits aboard and banked stay
// under the bar, and in seasons a baron with millions in its treasury
// never made the third planet its bases needed); anyone else vaultAt.
// A builder racing for bases needs only knobs.K.BaseTorpedoAt for each
// planet still to make: the torpedo (25,000) and a float are all a
// planet costs to start, colonists being free and its products bought
// as they are wanted, and the turns, not the credits, are what holds
// the bases up.
func genesisFunds(w *world.World, p agent.Persona) bool {
	have := w.Wealth() + w.Treasuries()
	if Racing(w, p) {
		// A torpedo aboard is paid for (torpedoes).
		if w.Status.Gear != nil && w.Status.Gear.GenesisTorpedoes > 0 {
			return true
		}
		// The ship that carries its colonists comes first (once the
		// catalogue is read): seasons made the first planets from a
		// 20-hold Merchant Cruiser and bought the Mule two days later.
		return (len(w.Ships) == 0 || BestShip(w, p)) && have >= int64(knobs.K.BaseTorpedoAt)
	}
	if Builder(p) {
		return have >= int64(knobs.K.GenesisAt*(len(w.Estate.Planets)+1))
	}
	return w.Wealth() >= vaultAt(w, p)
}

// travel moves toward a sector, by TransWarp when a jump pays
// (transwarp.go); it reports whether the rival is there.
func travel(ctx context.Context, r *agent.Rival, s int) (bool, error) {
	if r.W.Here == s {
		return true, nil
	}
	if ok, err := jump(ctx, r, s); ok || err != nil {
		return r.W.Here == s, err
	}
	from := r.W.Here
	_, err := r.Do(ctx, "move", map[string]any{"sector": s})
	if (agent.NoRoute(err) || unsafe(err)) && openWayHome(ctx, r, s) {
		_, err = r.Do(ctx, "move", map[string]any{"sector": s}) // survive.go
	}
	var f *agent.Failed
	if errors.As(err, &f) && f.Done.Reason == events.ReasonStopped && r.W.Here == from && r.W.HasDrive() {
		// Seen in seasons, not yet in a probe: an ISS at its gate
		// whose course to Sol stops at once ("No"), every time. A
		// step next door asks the drive and the autopilot nothing.
		if p := r.W.Path(func(n int) bool { return n == s }); len(p) > 1 {
			r.Logf("travel: stopped in %d: stepping to %d", from, p[0])
			_, err = r.Do(ctx, "move", map[string]any{"sector": p[0]})
		}
	}
	return false, err
}

// landOn lands on one of the rival's planets. One lost since the goal
// chose it (retake let it go) is left alone: the goal's own step bound
// ends it.
func landOn(ctx context.Context, r *agent.Rival, p *world.Planet) error {
	if p.Number > 0 && !slices.Contains(r.W.Estate.Planets, p) {
		return nil
	}
	args := map[string]any{"name": p.Name} // just made: no number yet
	if p.Number > 0 {
		args = map[string]any{"planet": p.Number}
	}
	_, err := r.Do(ctx, "land", args)
	var f *agent.Failed
	if errors.As(err, &f) && f.Done.Reason == events.ReasonBlocked && atEncounter(r) && r.W.Encounter.Kind == "planet" {
		// Another's now, past taking back: in a season a baron
		// retried such a planet ~1,000 times a day for ten days.
		r.Logf("estate: %s in %d is someone else's, guarded: lost", p.Name, p.Sector)
		r.W.LosePlanet(p)
		return nil // settle retreats
	}
	if pr := r.W.OnPrize(); err == nil && pr != nil && pr.Name == p.Name {
		return retake(ctx, r, p, pr)
	}
	return err
}

// retake answers finding one of its planets claimed by someone else
// while it was away (it landed, so no fighters stopped it: anyone may
// claim it). Seasons: a warlord claimed merchants' planets of 1.2M
// colonists days before their citadels, and with both sides claiming
// back on every landing one planet changed hands 28 times in a table.
// Whoever owns it when its level 2 citadel finishes keeps it, as the
// planet's fighters stop everyone else from then. So:
//
//   - a planet the rival made it claims back at once, and holds the
//     claim against the claimer: a grudge, which makes it hunted, so it
//     keeps its money out of a citadel below level 2 and races the
//     planet to level 2 first (safeLevel, Exposed), and gives its
//     hunters a target;
//   - a planet it took from someone it claims back only while it can
//     hold it (holdable); otherwise it lets it go, rather than fight
//     the maker for a planet it would lose again.
func retake(ctx context.Context, r *agent.Rival, p *world.Planet, pr *world.Prize) error {
	owner := pr.Owner
	if p.Taken && !holdable(pr) {
		r.Logf("estate: %s in %d was claimed back by %s, citadel %d: not ours to hold, let go", p.Name, pr.Sector, owner, pr.Citadel)
		r.W.LosePlanet(p)
		_, err := r.Do(ctx, "liftoff", nil)
		return err
	}
	_, err := r.Do(ctx, "claim", nil)
	if err == nil {
		r.Logf("estate: took %s in %d back from %s", p.Name, pr.Sector, owner)
		if v := r.W.Landed(); v != nil {
			v.Taken = p.Taken // the claim made it a new record: still its maker's
		}
		if !p.Taken {
			r.W.Offended(owner, claimGrudge)
		}
	}
	return err
}

// claimGrudge is the grudge a claimed planet leaves: as much as an
// invasion's (planet_invaded mail).
const claimGrudge = 3

// makePlanet fires a Genesis torpedo here and looks at the sector
// again: landing needs the new planet in the sector display. Shared by
// building (Genesis) and busting (evil.go). made false: no planet.
func makePlanet(ctx context.Context, r *agent.Rival, name string) (bool, error) {
	d, err := r.Do(ctx, "genesis", map[string]any{"name": name})
	if d == nil || !d.OK {
		return false, err
	}
	_, err = r.Do(ctx, "look", nil)
	return true, err
}

// planetName names the rival's planets after it: "Oro Prime" first,
// its capital, then "Oro II".
func planetName(r *agent.Rival) string {
	f := strings.Fields(r.Name)
	base := f[len(f)-1]
	if n := len(r.W.Estate.Planets); n > 0 {
		return fmt.Sprintf("%s %s", base, []string{"II", "III", "IV", "V"}[min(n-1, 3)])
	}
	return base + " Prime"
}

// Genesis makes a planet: it picks a site, confirms it has no back door
// (site.go), buys a torpedo, fires it there, and lands to learn the
// planet's number.
type Genesis struct {
	tries   int
	made    bool
	spread  bool // a stacked site refused: choose apart (stackSite)
	stacked bool // the site is one of its own planets' sectors
}

func (*Genesis) Name() string { return "genesis" }

func (g *Genesis) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w, e := r.W, &r.W.Estate
	if g.made {
		if p := w.Landed(); p != nil {
			_, err := r.Do(ctx, "liftoff", nil)
			return agent.Done, err
		}
		for _, p := range e.Planets {
			if p.Number == 0 && p.Sector == w.Here {
				return agent.Running, landOn(ctx, r, p)
			}
		}
		return agent.Done, nil
	}
	if e.Site != 0 && !g.stacked {
		if k, _ := w.SpotKey(e.Site); k == 0 || w.Backdoor[k] {
			e.Site = 0 // no longer believed (a back door found since)
		}
	}
	if e.Site == 0 && !g.spread {
		if st := stackSite(w, r.P); st != 0 {
			e.Site, g.stacked = st, true
			r.Logf("site: %d, beside its own planets", st)
		}
	}
	if e.Site == 0 {
		if g.tries >= 3 || !chooseSite(r) {
			r.Logf("genesis: no site for a base")
			return agent.Done, nil
		}
		g.tries++
	}
	if !g.stacked && !w.SpotConfirmed(e.Site) {
		return agent.Running, confirmSite(ctx, r)
	}
	if w.Status.Gear == nil || w.Status.Gear.GenesisTorpedoes == 0 {
		return g.buy(ctx, r)
	}
	if here, err := travel(ctx, r, e.Site); !here {
		if agent.NoRoute(err) || unsafe(err) {
			r.Logf("genesis: %v", err)
			return agent.Done, nil
		}
		return agent.Running, err
	}
	if claimed(w, w.Here) {
		// What it sees on arrival beats what it knew when it chose:
		// another trader built here today, or its fighters are near.
		r.Logf("genesis: %d is in another trader's reach now: choosing again", w.Here)
		e.Site = 0
		return agent.Running, nil
	}
	name := planetName(r)
	made, err := makePlanet(ctx, r, name)
	if made {
		g.made = true
		r.Logf("genesis: made %s in %d", name, w.Here)
		e.Site = 0
		return agent.Running, err
	}
	if g.stacked && unsafe(err) {
		// The game allows fewer planets in a sector than stackSite
		// counts on (a sysop's setting): a site of its own after all.
		r.Logf("genesis: no room for another planet in %d: choosing apart", w.Here)
		e.Site, g.stacked, g.spread = 0, false, true
		return agent.Running, nil
	}
	return agent.Done, err
}

func (g *Genesis) buy(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	if here, st, err := goShop(ctx, r, "genesis", r.W.StarDock()); !here {
		return st, err
	}
	n, err := acquire(ctx, r, "genesis", map[string]int{"genesis_torpedoes": torpedoes(r.W, r.P)})
	if n == 0 || err != nil {
		return agent.Done, err
	}
	return agent.Running, nil // the torpedo is in the gear: on to the site
}

func unsafe(err error) bool {
	var f *agent.Failed
	return errors.As(err, &f) && f.Done.Reason == events.ReasonRefused
}

// WantCitadel says which planet can build its citadel's next level now,
// by the rival's own reckoning of what is on it, up to the level the
// persona builds to (topLevel); nil for none.
func WantCitadel(w *world.World, pr agent.Persona) *world.Planet {
	for _, p := range w.Estate.Planets {
		n := w.Now(p)
		need, ok := citadelNeed[n.Citadel+1]
		if !ok || n.Citadel >= topLevel(w, pr) || p.Number == 0 || n.BuildDays > 0 || n.Population() < need[0] {
			continue
		}
		if n.Amount[0] >= need[1] && n.Amount[1] >= need[2] && n.Amount[2] >= need[3] {
			return p
		}
	}
	return nil
}

// Citadel lands on a planet and builds its citadel's next level.
type Citadel struct{ tried bool }

func (*Citadel) Name() string { return "citadel" }

func (c *Citadel) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	p := WantCitadel(w, r.P)
	if p == nil || c.tried {
		if w.Landed() != nil {
			_, err := r.Do(ctx, "liftoff", nil)
			return agent.Done, err
		}
		return agent.Done, nil
	}
	if here, err := travel(ctx, r, p.Sector); !here {
		if agent.NoRoute(err) || unsafe(err) {
			return agent.Done, nil
		}
		return agent.Running, err
	}
	if w.Landed() == nil {
		return agent.Running, landOn(ctx, r, p)
	}
	c.tried = true
	d, err := r.Do(ctx, "build_citadel", nil)
	if d != nil && d.OK {
		r.Logf("citadel: %s building level %d", p.Name, w.Now(p).Citadel+1)
	} else if d != nil {
		r.Logf("citadel: %s: %s", p.Name, d.Error)
	}
	if unsafe(err) {
		err = nil
	}
	return agent.Running, err
}

// vault is the planet the rival keeps its money on: the first whose
// citadel it trusts.
func vault(w *world.World, p agent.Persona) *world.Planet {
	for _, pl := range w.Estate.Planets {
		if pl.Number > 0 && w.Now(pl).Citadel >= safeLevel(w, p, pl) {
			return pl
		}
	}
	return nil
}

// WantStash says whether to go to the treasury now: to put the day's
// surplus away before tomorrow's tax, when the turns are nearly down to
// the trip, or to draw working capital when nothing is left aboard or
// in the bank.
func WantStash(w *world.World, p agent.Persona) bool {
	v := vault(w, p)
	if v == nil || !Vaults(w, p) {
		return false
	}
	if w.Credits() < working(w)/4 && w.Bank == 0 && w.Now(v).Treasury > 0 && w.Status.Credits != nil {
		return true
	}
	if n := toStash(w, p); n < int64(knobs.K.StashMin) && -n < int64(knobs.K.StashMin) {
		return false
	}
	return w.Turns() >= 0 && w.Turns() <= turnsTo(w, v.Sector)+knobs.K.BankTurns
}

// Stash takes credits to the planet's treasury, or draws working
// capital from it; with Draw, that much more (the ISS's price,
// WantDraw).
type Stash struct {
	Draw   int64
	done   bool
	ranked bool
}

func (*Stash) Name() string { return "stash" }

func (s *Stash) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if !s.ranked && len(w.Estate.Planets) > 0 {
		s.ranked = true
		if did, err := rankFirst(ctx, r, w.Estate.Planets[0]); did {
			return agent.Running, err
		}
	}
	v := vault(w, r.P)
	if s.done || v == nil {
		if w.Landed() != nil {
			_, err := r.Do(ctx, "liftoff", nil)
			return agent.Done, err
		}
		return agent.Done, nil
	}
	if here, err := travel(ctx, r, v.Sector); !here {
		if agent.NoRoute(err) || unsafe(err) {
			return agent.Done, nil
		}
		return agent.Running, err
	}
	if w.Landed() == nil {
		return agent.Running, landOn(ctx, r, v)
	}
	s.done = true
	if s.Draw > 0 {
		args := map[string]any{"withdraw": min(w.Now(v).Treasury, s.Draw)}
		d, err := r.Do(ctx, "treasury", args)
		if d != nil {
			r.Logf("stash: drawing %d at %s: ok %v %s", s.Draw, v.Name, d.OK, d.Error)
		}
		if unsafe(err) {
			err = nil
		}
		return agent.Running, err
	}
	return agent.Running, settle(ctx, r, v, "stash")
}

// settle moves credits between the ship and the treasury of the planet
// landed on, v, as toStash says: the surplus in, or back out what the
// ship is short of working capital or the treasuries are over the cap.
// Shared by Stash and Remain.
func settle(ctx context.Context, r *agent.Rival, v *world.Planet, who string) error {
	w := r.W
	n := toStash(w, r.P)
	if n < 0 { // short of working capital, or over the cap
		n = -min(w.Now(v).Treasury, -n) // no more than the treasury holds
	}
	if n == 0 {
		return nil
	}
	args := map[string]any{"deposit": n}
	if n < 0 {
		args = map[string]any{"withdraw": -n}
	}
	d, err := r.Do(ctx, "treasury", args)
	if d != nil {
		r.Logf("%s: %v at %s: ok %v %s, treasury %d", who, args, v.Name, d.OK, d.Error, v.Treasury)
	}
	if unsafe(err) {
		err = nil
	}
	if err == nil {
		err = guard(ctx, r, v)
	}
	if err == nil {
		err = arm(ctx, r, v)
	}
	return err
}

// guardKeep is the fighters a ship keeps when it leaves some on its
// planet.
const guardKeep = 150

// guard leaves the ship's fighters beyond guardKeep on the treasury's
// planet, up to knobs.K.VaultGuard on it: from level 2 a raider must
// destroy them all before it can land, losing about three of its own
// for each (measured), so a few hundred keep a pirate's army off
// millions; the planet makes more each day. The ship keeps guardKeep
// (its money in the treasury, its shopping seldom has spare credits to
// buy them again). Hunters keep theirs for prey; below level 2 they
// would stop nobody.
func guard(ctx context.Context, r *agent.Rival, v *world.Planet) error {
	w := r.W
	if r.P.Hunts() || w.Now(v).Citadel < 2 {
		return nil
	}
	n := min(knobs.K.VaultGuard-w.Now(v).Fighters, w.Fighters()-guardKeep)
	if n < knobs.K.MinBuy {
		return nil
	}
	d, err := r.Do(ctx, "planet", map[string]any{"leave": map[string]any{"fighters": n}})
	if d != nil {
		r.Logf("guard: %d fighters left on %s: ok %v %s", n, v.Name, d.OK, d.Error)
	}
	if unsafe(err) {
		err = nil
	}
	return err
}
