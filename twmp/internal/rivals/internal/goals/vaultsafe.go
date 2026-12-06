package goals

import (
	"context"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// Vault safety below level 2. A pirate lands on a level 1 planet and
// empties its treasury (round 2 seasons: 1.4M-2.1M a raid in 3 of 10
// mixed seasons, the same planet each time, the pirate having landed
// there on day 4, when it held nothing). The owner saw no killer in the
// news and no attack, so hunted said all was quiet. The signs it can
// see: an evil trader, or one in a warship, in the rankings (read once
// a day, no turns, while the money would go to a level 1 treasury),
// and another trader seen in the planet's sector lately. Armed
// strangers seen anywhere are left out: barons and careful merchants
// arm to defend, and every merchant would then wait for level 2.

// raiderSign is why the rival thinks a raider may land on planet pl,
// "" when it sees none.
func raiderSign(w *world.World, pl *world.Planet) string {
	if n := w.RaiderRanked(pl.Sector); n != "" {
		return n + " in the rankings"
	}
	if n := w.SeenAt(pl.Sector); n != "" {
		return n + " seen at the planet"
	}
	return ""
}

// rankFirst reads today's rankings before money goes to a level 1
// treasury, at most once a day (an evil or warship trader in them is
// a raiderSign). It says whether it did.
func rankFirst(ctx context.Context, r *agent.Rival, pl *world.Planet) (bool, error) {
	w := r.W
	if w.Ranks != nil || r.P.Caution() <= 0 || pl == nil || w.Now(pl).Citadel >= 2 {
		return false, nil
	}
	_, err := r.Do(ctx, "rankings", nil)
	if w.Ranks == nil {
		w.Ranks = map[string]events.Ranked{} // read or not, once a day
	}
	if s := raiderSign(w, pl); s != "" {
		r.Logf("vault: %s holds no money below level 2: %s", pl.Name, s)
	}
	return true, ignoreFailed(err)
}

// Vault safety from level 2. A citadel's fighters must all be destroyed
// before anyone lands, and a raider fights them only when it can spare
// what they cost and the treasury is worth it (plunder.go worthCost).
// Round 3: a merchant's 1.76M sat on 522 fighters while an evil
// pirate with 3,524 roamed, and the pirate took it on the night it
// guessed the merchant slept there (digout.go), then destroyed the
// merchant's ship twice on the planet it kept coming back to. A
// veteran with a fat treasury and a known raider about guards it with
// half again the raider's fighters (VaultGuardShare percent: a guard
// sized to the 2,500 a pirate was seen with met 4,642), bought from the
// treasury itself (no more than VaultGuardSpend percent of all its
// money), and doesn't sleep on it until the guard is met, nor on a
// planet a raider landed on lately.

// vaultWant is the fighters planet v should hold against the known
// raider (world.KnownRaider), and who it is: 0 and "" when the citadel
// is below bedLevel, no raider is known, or the money at stake is
// under knobs.K.VaultThreatAt (StashMin for a planet raided lately: a
// raider comes back every PlanetRetry days to what it took once). The
// money at stake counts what the ship will put in tonight: round 3's
// merchant+pirate table had a 1.95M deposit, held aboard until level 2
// was up, taken the same night. Hunters keep their fighters for prey
// (guard).
func vaultWant(w *world.World, p agent.Persona, v *world.Planet) (int, string) {
	if p.Hunts() || v == nil || v.Number == 0 || knobs.K.VaultThreatAt <= 0 {
		return 0, ""
	}
	now := w.Now(v)
	if now.Citadel < bedLevel {
		return 0, ""
	}
	stake := now.Treasury
	if v == vault(w, p) {
		stake += max(0, toStash(w, p))
	}
	at := int64(knobs.K.VaultThreatAt)
	if w.RaidedBy(v.Name) != "" || w.Age(v.Robbed) <= knobs.K.GrudgeDays {
		at = int64(knobs.K.StashMin)
	}
	if stake < at {
		return 0, ""
	}
	who, f := w.KnownRaider()
	if who == "" {
		return 0, ""
	}
	// The guard is bought once and stays, while the money behind it
	// grows (4% a night, and the day's trading): its cost is weighed
	// against all the rival has, not tonight's treasury alone.
	all := w.Treasuries() + w.Wealth()
	want := f * knobs.K.VaultGuardShare / 100
	if most := int(all * int64(knobs.K.VaultGuardSpend) / 100 / max(1, Price(w, "fighters"))); want > most {
		want = most
	}
	return want, who
}

// vaultShort is the planet whose guard falls furthest short of
// vaultWant, the fighters it lacks and the raider; nil if none does.
func vaultShort(w *world.World, p agent.Persona) (*world.Planet, int, string) {
	var v *world.Planet
	short, who := 0, ""
	for _, pl := range w.Estate.Planets {
		want, n := vaultWant(w, p, pl)
		if s := want - w.Now(pl).Fighters; s > short {
			v, short, who = pl, s, n
		}
	}
	return v, short, who
}

// fortifyKeep is the fighters the ship keeps when it guards its vault:
// guardKeep, or a quarter of what it carries in a small ship.
func fortifyKeep(w *world.World) int {
	if lim := w.Status.ShipLimits; lim != nil {
		return min(guardKeep, lim.Fighters/4)
	}
	return guardKeep
}

// WantFortify says whether to guard a vault now (Fortify): one falls
// short by knobs.K.MinBuy or more, a shop is known, the ship can carry
// fighters to it, and the day has turns for a trip.
func WantFortify(w *world.World, p agent.Persona) bool {
	lim := w.Status.ShipLimits
	if knobs.K.FortifyTurns <= 0 || w.InPod() || lim == nil || w.Status.Fighters == nil || lim.Fighters < 4*knobs.K.MinBuy {
		return false
	}
	v, short, _ := vaultShort(w, p)
	if v == nil || short < knobs.K.MinBuy {
		return false
	}
	shop, _, ok := w.Shop()
	return ok && w.Turns() > 2*(turnsTo(w, shop)+turnsTo(w, v.Sector))+knobs.K.BankTurns
}

// Fortify guards the vault vaultShort names: at the planet it leaves
// the fighters aboard (but fortifyKeep) and draws credits for a load,
// at the nearest class 0 port it buys the load, and so on until the
// guard is met or knobs.K.FortifyTurns are spent.
type Fortify struct {
	v      *world.Planet
	p      agent.Persona
	who    string
	used   int  // TurnsUsed when it began
	toShop bool // bound for the shop with credits for a load
	landed bool // landed this visit, the fighters left and credits drawn
}

func (*Fortify) Name() string { return "fortify" }

func (g *Fortify) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if g.v == nil {
		var short int
		if g.v, short, g.who = vaultShort(w, r.P); g.v == nil {
			return agent.Done, nil
		}
		g.used, g.p = w.TurnsUsed(), r.P
		r.Logf("fortify: %s known to raid (%d fighters): %s (treasury %d, %d aboard) needs %d more than its %d fighters",
			g.who, max(w.SeenArmed(g.who), knobs.K.WrongedThreat), g.v.Name, w.Now(g.v).Treasury, w.Credits(), short, w.Now(g.v).Fighters)
	}
	shop, _, ok := w.Shop()
	spent := w.TurnsUsed()-g.used >= knobs.K.FortifyTurns ||
		w.Turns() <= 2*(turnsTo(w, shop)+turnsTo(w, g.v.Sector))+knobs.K.BankTurns
	if g.toShop && ok && !spent {
		if here, st, err := goShop(ctx, r, "fortify", shop); !here {
			if st == agent.Done {
				g.toShop = false // no way there today: take what is aboard home
			}
			return agent.Running, err
		}
		g.toShop, g.landed = false, false
		n := g.load(w)
		if n < knobs.K.MinBuy {
			return agent.Running, nil
		}
		_, err := acquire(ctx, r, "fortify", map[string]int{"fighters": n})
		return agent.Running, err
	}
	if g.landed {
		return g.leave(ctx, r, spent || !ok)
	}
	if w.Fighters() <= fortifyKeep(w) && (spent || !ok) {
		return agent.Done, nil // nothing to bring, no time for more
	}
	if here, err := travel(ctx, r, g.v.Sector); !here {
		if agent.NoRoute(err) || unsafe(err) {
			return agent.Done, nil
		}
		return agent.Running, err
	}
	if w.Landed() == nil {
		g.landed = true
		return agent.Running, landOn(ctx, r, g.v)
	}
	g.landed = true
	return agent.Running, nil
}

// leave, landed on the vault, leaves the fighters aboard but
// fortifyKeep, draws the credits for the next load, and lifts off,
// bound for the shop unless done.
func (g *Fortify) leave(ctx context.Context, r *agent.Rival, done bool) (agent.Status, error) {
	w := r.W
	if w.Landed() != g.v {
		g.landed = false
		return agent.Done, nil // lost, or landed elsewhere: try again tomorrow
	}
	if n := w.Fighters() - fortifyKeep(w); n > 0 {
		before := g.v.Fighters
		d, err := r.Do(ctx, "planet", map[string]any{"leave": map[string]any{"fighters": n}})
		if d != nil && d.OK && g.v.Fighters == before {
			g.v.Fighters += n // no display since: count them
		}
		r.Logf("fortify: %d fighters left on %s, %d there: %v", n, g.v.Name, g.v.Fighters, err)
		if err != nil && !unsafe(err) {
			return agent.Running, err
		}
	}
	want, _ := vaultWant(w, r.P, g.v)
	short := want - w.Now(g.v).Fighters
	if !done && short >= knobs.K.MinBuy {
		price := Price(w, "fighters")
		cost := int64(min(short, g.room(w))) * (price + price/5)
		if n := min(w.Now(g.v).Treasury, cost+working(w)-w.Credits()); n > 0 {
			if _, err := r.Do(ctx, "treasury", map[string]any{"withdraw": n}); err != nil && !unsafe(err) {
				return agent.Running, err
			}
		}
		g.toShop = true
	}
	g.landed = false
	_, err := r.Do(ctx, "liftoff", nil)
	if !g.toShop {
		return agent.Done, err
	}
	return agent.Running, err
}

// room is the fighters the ship can take on.
func (g *Fortify) room(w *world.World) int {
	if lim := w.Status.ShipLimits; lim != nil {
		return max(0, lim.Fighters-w.Fighters())
	}
	return 0
}

// load is the fighters to buy at the shop: what the vault still lacks
// beyond those aboard, as far as the room goes.
func (g *Fortify) load(w *world.World) int {
	want, _ := vaultWant(w, g.p, g.v)
	return min(g.room(w), want-w.Now(g.v).Fighters-max(0, w.Fighters()-fortifyKeep(w)))
}

// sleepsOn says whether the rival may sleep on planet pl tonight: not
// while a raider who landed on it or attacked it, by its mail, may come
// back (knobs.K.ThreatDays), nor while its guard falls short of
// vaultWant. A raider digs out the trader it guesses sleeps on its
// richest planet (round 3: two ships lost in two nights on the same
// planet, and one taken with the 3.2M treasury it slept on).
func sleepsOn(w *world.World, p agent.Persona, pl *world.Planet) bool {
	if r := w.Raids[pl.Name]; r != nil && w.RaidedBy(pl.Name) != "" && w.Age(r.Date) <= knobs.K.ThreatDays {
		return false
	}
	want, _ := vaultWant(w, p, pl)
	return w.Now(pl).Fighters >= want
}
