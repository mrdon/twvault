package goals

import (
	"context"
	"errors"
	"fmt"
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
// whole game: Genesis, colonists, citadel, treasury. Who goes that way
// is the persona's: a Build-minded rival builds for its own sake; a
// cautious one wants a safe store for its surplus once rich; a hoarder
// keeps its cash aboard (the fat target players learn to hunt), and a
// merchant trades on as before.

// genesisPrice is a Genesis torpedo at the Emporium (measured); the
// planet bust (evil.go) pays it too.
const genesisPrice = 25000

// Builder says whether building planets is the rival's own game.
func Builder(p agent.Persona) bool { return p.Build >= 6 }

// VaultMinded says whether the rival keeps its money on a planet once
// rich: builders, and cautious rivals that aren't hoarders.
func VaultMinded(p agent.Persona) bool {
	return Builder(p) || p.Caution() >= 7 && p.Hoard <= 7
}

// citadelNeed is what each level takes: colonists (thousands) on the
// planet, then fuel ore, organics and equipment on it (1.03d).
var citadelNeed = map[int][4]int{
	1: {500, 300, 200, 250},
	2: {1000, 200, 50, 250},
	3: {2000, 500, 250, 500},
}

// safeLevel is the citadel level the rival trusts with its money: a
// careful one waits for level 2, whose fighters stop anyone landing; a
// bolder one banks on level 1, which anyone can land on and empty.
func safeLevel(p agent.Persona) int {
	if p.Caution() >= 5 {
		return 2
	}
	return 1
}

// maxPlanets is how many planets the rival wants: a second for a
// devoted builder, once the first is safe.
//
// In the ISS stage the planets are its income, and a class M planet
// fills up (crowded, colonize.go): a builder with the drive makes
// another once every planet it has is full, up to maxEstate.
func maxPlanets(w *world.World, p agent.Persona) int {
	n := 1
	if p.Build >= 8 && len(w.Estate.Planets) > 0 && w.Now(w.Estate.Planets[0]).Citadel >= 2 {
		n = 2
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
	if !VaultMinded(p) || len(w.Estate.Planets) >= maxPlanets(w, p) || w.StarDock() == 0 || w.InPod() {
		return false
	}
	at := knobs.K.VaultAt
	if Builder(p) {
		at = knobs.K.GenesisAt * (len(w.Estate.Planets) + 1)
	}
	return w.Wealth() >= int64(at)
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

// landOn lands on one of the rival's planets.
func landOn(ctx context.Context, r *agent.Rival, p *world.Planet) error {
	args := map[string]any{"name": p.Name} // just made: no number yet
	if p.Number > 0 {
		args = map[string]any{"planet": p.Number}
	}
	_, err := r.Do(ctx, "land", args)
	return err
}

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
	tries int
	made  bool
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
	if e.Site != 0 {
		if k, _ := w.SpotKey(e.Site); k == 0 || w.Backdoor[k] {
			e.Site = 0 // no longer believed (a back door found since)
		}
	}
	if e.Site == 0 {
		if g.tries >= 3 || !chooseSite(r) {
			r.Logf("genesis: no site for a base")
			return agent.Done, nil
		}
		g.tries++
	}
	if !w.SpotConfirmed(e.Site) {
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
	name := planetName(r)
	made, err := makePlanet(ctx, r, name)
	if made {
		g.made = true
		r.Logf("genesis: made %s in %d", name, w.Here)
		e.Site = 0
		return agent.Running, err
	}
	return agent.Done, err
}

func (g *Genesis) buy(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	dock := r.W.StarDock()
	if here, err := travel(ctx, r, dock); !here {
		if agent.NoRoute(err) || unsafe(err) {
			return agent.Done, nil
		}
		return agent.Running, err
	}
	if err := withdraw(ctx, r, genesisPrice); err != nil {
		return agent.Done, err
	}
	d, err := r.Do(ctx, "buy", map[string]any{"items": map[string]any{"genesis_torpedoes": 1}})
	if d != nil {
		r.Logf("genesis: bought %v", bought(d.Bought))
	}
	if err = declined(r, "genesis", err); err != nil || d == nil || len(d.Bought) == 0 {
		return agent.Done, err
	}
	_, err = r.Do(ctx, "info", nil) // the torpedo in the gear
	return agent.Running, err
}

func unsafe(err error) bool {
	var f *agent.Failed
	return errors.As(err, &f) && f.Done.Reason == events.ReasonRefused
}

// WantCitadel says which planet can build its citadel's next level now,
// by the rival's own reckoning of what is on it; nil for none.
func WantCitadel(w *world.World) *world.Planet {
	for _, p := range w.Estate.Planets {
		n := w.Now(p)
		need, ok := citadelNeed[n.Citadel+1]
		if !ok || p.Number == 0 || n.BuildDays > 0 || n.Population() < need[0] {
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
	p := WantCitadel(w)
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
		if pl.Number > 0 && w.Now(pl).Citadel >= safeLevel(p) {
			return pl
		}
	}
	return nil
}

// toStash is what to put in the treasury: what is aboard above working
// capital, as far as knobs.K.TreasuryCap goes; negative is what to take
// out to bring the treasuries back to it.
func toStash(w *world.World) int64 {
	n := w.Credits() - working(w)
	if c := int64(knobs.K.TreasuryCap); c > 0 {
		n = min(n, c-w.Treasuries())
	}
	return n
}

// WantStash says whether to go to the treasury now: to put the day's
// surplus away before tomorrow's tax, when the turns are nearly down to
// the trip, or to draw working capital when nothing is left aboard or
// in the bank.
func WantStash(w *world.World, p agent.Persona) bool {
	v := vault(w, p)
	if v == nil || !VaultMinded(p) {
		return false
	}
	if w.Credits() < working(w)/4 && w.Bank == 0 && w.Now(v).Treasury > 0 && w.Status.Credits != nil {
		return true
	}
	if n := toStash(w); n < int64(knobs.K.StashMin) && -n < int64(knobs.K.StashMin) {
		return false
	}
	return w.Turns() >= 0 && w.Turns() <= turnsTo(w, v.Sector)+knobs.K.BankTurns
}

// Stash takes credits to the planet's treasury, or draws working
// capital from it; with Draw, that much more (the ISS's price,
// WantDraw).
type Stash struct {
	Draw int64
	done bool
}

func (*Stash) Name() string { return "stash" }

func (s *Stash) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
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
			r.Logf("stash: drawing %d for the Imperial StarShip at %s: ok %v %s", s.Draw, v.Name, d.OK, d.Error)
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
	n := toStash(w)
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
	return err
}
