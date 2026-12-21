package goals

import (
	"context"
	"errors"
	"fmt"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// The evil path, in the order veterans play it: trade for money and a
// ship with holds, bust planets for experience (which also costs
// alignment), jettison colonists if alignment is still above the
// thieves' -100, then sell-steal (SSM): sell a product to a port that
// buys it, steal it back, and again, moving to the next such port when
// busted. In 1.03d stealing back what was just sold works at one port
// and leaves the port's stock as it was (measured), so it drains no
// port for honest traders. Facts are in world/evil.go. Each stage's
// numbers lean on the persona: a bolder thief wants less experience
// and steals more holds at a time; a hoarder keeps more back from
// Genesis torpedoes.

// A planet bust's numbers (measured; prices in prices.go).
const (
	// bustExp is the experience one planet bust gains: 25 for the
	// Genesis torpedo, 50 for blowing the planet up.
	bustExp = 75
	// bustAlign is the alignment one planet bust takes: +10 for the
	// torpedo, -50 for blowing the planet up.
	bustAlign = 40
	// stockGenesis is the Genesis torpedoes most ships carry, for a
	// ship whose class limits aren't known yet.
	stockGenesis = 5
)

// bustCost is one planet bust's gear: a Genesis torpedo and an Atomic
// Detonator.
func bustCost(w *world.World) int64 {
	return Price(w, "genesis_torpedoes") + Price(w, "atomic_detonators")
}

// genesisRoom is the Genesis torpedoes the ship carries: its class's
// limit (0-10, ShipLimits).
func genesisRoom(w *world.World) int {
	if lim := w.Status.ShipLimits; lim != nil {
		return lim.GenesisTorpedoes
	}
	return stockGenesis
}

// bustGear is what a trip for loops planet busts buys: a torpedo and a
// detonator a bust, less any left aboard from a trip cut short.
func bustGear(w *world.World, loops int) map[string]int {
	var g events.Gear
	if w.Status.Gear != nil {
		g = *w.Status.Gear
	}
	out := map[string]int{}
	if n := loops - g.GenesisTorpedoes; n > 0 {
		out["genesis_torpedoes"] = n
	}
	if n := loops - g.AtomicDetonators; n > 0 {
		out["atomic_detonators"] = n
	}
	return out
}

// StealExp is the experience a thief wants before it steals: fewer
// busts (measured: about 2% a steal at experience/20 holds, a quarter
// at experience/10). Boldness 5 keeps the knob; 10 wants a third less.
func StealExp(p agent.Persona) int { return knobs.K.StealExp * (20 - p.Boldness) / 15 }

// stealHolds is the holds the rival steals at a time: its experience
// over a divisor that falls with Boldness, as far as the holds go.
func stealHolds(w *world.World, p agent.Persona) int {
	div := max(5, knobs.K.StealDiv*(20-p.Boldness)/15)
	return min(w.Holds(), w.Experience()/div)
}

// Evil says whether ports' thievery menus are open to the rival.
func Evil(w *world.World) bool {
	return w.Status.Alignment != nil && w.Alignment() <= world.EvilAlignment
}

// WantPlanetBust says whether an evil rival should buy Genesis
// torpedoes and detonators to bust planets today: with a ship worth
// stealing with and money to spare above its reserve, and either short
// of the experience it wants (only an impatient one, bolder than it is
// thrifty, pays for experience; the others trade for it) or too good
// for one jettison to make it evil: the login tax raises alignment
// (about 1 per 1,500 paid, outlaw.go), faster than a hold of colonists
// a day lowers it.
func WantPlanetBust(w *world.World, p agent.Persona) bool {
	return (p.Evil() || Outlaw(p)) && w.Holds() >= knobs.K.StealHolds && bustLoops(w, p) > 0 &&
		w.StarDock() != 0 && !w.InPod()
}

// bustLoops is how many planets to bust on one trip: as many as the
// experience wanted (if impatient) or the alignment needs, as far as
// the money above the reserve goes.
func bustLoops(w *world.World, p agent.Persona) int {
	spare := w.Wealth() - int64(agent.Scale(knobs.K.BustReserve, p.Hoard))
	need, line := 0, world.EvilAlignment
	if Outlaw(p) {
		// An outlaw (outlaw.go) busts only for alignment, to its own
		// line: a kill of an evil trader raised a pirate's by 200 in a
		// day, past what jettisons undo while the tax pushes it up.
		line = outlawLine
	} else if p.Boldness >= p.Hoard {
		need = (StealExp(p) - w.Experience() + bustExp - 1) / bustExp
	}
	if knobs.K.Bounties > 0 {
		// The Underground takes it the rest of the way at a quarter of
		// a bust's price a point (bounty.go), once below its door's line.
		line = max(line, barredFrom-1)
	}
	if w.Status.Alignment != nil {
		// What the day's jettison can't do, at 40 a planet.
		over := w.Alignment() - line - w.Holds()
		need = max(need, (over+bustAlign-1)/bustAlign)
	}
	return max(0, min(genesisRoom(w), int(spare/bustCost(w)), need))
}

// WantJettison says whether to kill colonists today: the rival has the
// experience to steal but not yet the alignment, and hasn't used the
// day's one jettison that counts.
func WantJettison(w *world.World, p agent.Persona) bool {
	return p.Evil() && !Evil(w) && w.Status.Alignment != nil && w.Experience() >= StealExp(p) &&
		w.Holds() >= knobs.K.StealHolds && !w.Crime.Jettisoned && !w.TerraEmpty && !w.InPod() && w.Turns() > 30
}

// CanSteal says whether the rival can sell-steal now.
func CanSteal(w *world.World, p agent.Persona) bool {
	return p.Evil() && Evil(w) && !w.InPod() && stealHolds(w, p) >= knobs.K.StealMin
}

// StealTurns is the turns a steal day spends stealing: a share that
// grows with Villainy; trading has the rest.
func StealTurns(r *agent.Rival) int {
	return max(0, r.W.Turns()) * min(90, knobs.K.StealShare*r.P.Villainy/10) / 100
}

// outsideFed is a path to the nearest sector outside FedSpace without
// planets, nil if here is one: where cargo may be dumped and a Genesis
// torpedo's planet is the only one to land on.
func outsideFed(w *world.World) ([]int, bool) {
	ok := func(s int) bool {
		sec := w.Sectors[s]
		return !w.FedSpace(s) && sec != nil && len(sec.Planets) == 0
	}
	if ok(w.Here) {
		return nil, true
	}
	p := w.Path(ok)
	return p, p != nil
}

// Jettison takes colonists aboard at Terra and dumps them outside
// FedSpace: one alignment point a hold, the day's first time only.
type Jettison struct{ landed bool }

func (*Jettison) Name() string { return "jettison" }

func (g *Jettison) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if !g.landed {
		// Terra fills only empty holds, and dumping the cargo first
		// might spend the day's one jettison that counts: sell it.
		for _, prod := range world.Products {
			if w.Cargo(prod) == 0 {
				continue
			}
			p := w.Path(func(s int) bool { return w.Buys(s, prod) && !w.Busted[s] })
			if w.Buys(w.Here, prod) && !w.Busted[w.Here] {
				_, err := r.Do(ctx, "trade", map[string]any{"sell": map[string]any{prod: "all"}})
				if err != nil {
					return agent.Done, err
				}
				return agent.Running, nil
			}
			if p == nil {
				return agent.Done, nil
			}
			_, err := r.Do(ctx, "move", map[string]any{"sector": p[len(p)-1]})
			return agent.Running, err
		}
	}
	if w.Status.Colonists == nil || *w.Status.Colonists == 0 {
		if g.landed {
			return agent.Done, nil // Terra gave none
		}
		if w.Here != 1 {
			_, err := r.Do(ctx, "move", map[string]any{"sector": 1})
			if agent.NoRoute(err) {
				return agent.Done, nil
			}
			return agent.Running, err
		}
		g.landed = true
		if _, err := r.Do(ctx, "land", nil); err != nil {
			return agent.Done, err
		}
		_, err := r.Do(ctx, "planet", map[string]any{"take": map[string]any{"colonists": "max"}})
		if unsafe(err) {
			// Terra drained by the other traders (world/terra.go): no
			// jettison today, and not a failure.
			w.TerraRanDry()
			r.Logf("jettison: Terra has no colonists today: %v", err)
			return agent.Done, nil
		}
		return agent.Running, err
	}
	if WantRemain(r) || WantPark(r) {
		// Tonight's bed or parking spot first: a bust trip run to
		// the last turn leaves the ship out in space (park.go). The
		// torpedoes keep for tomorrow.
		return agent.Done, nil
	}
	p, ok := outsideFed(w)
	if !ok {
		return agent.Done, nil
	}
	if len(p) > 0 {
		_, err := r.Do(ctx, "move", map[string]any{"sector": p[len(p)-1]})
		return agent.Running, err
	}
	before := w.Alignment()
	w.Crime.Jettisoned = true // the day's one that counts, whatever comes of it
	_, err := r.Do(ctx, "jettison", nil)
	if _, ierr := r.Do(ctx, "info", nil); ierr == nil {
		r.Logf("jettison: alignment %d -> %d", before, w.Alignment())
	}
	return agent.Done, err
}

// PlanetBust buys Genesis torpedoes and Atomic Detonators at the
// StarDock, then makes a planet and blows it up, again and again: 75
// experience and -40 alignment a planet, no turns.
type PlanetBust struct {
	loops  int
	bought bool
	made   int
}

func (*PlanetBust) Name() string { return "planet bust" }

func (g *PlanetBust) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	gear := w.Status.Gear
	if gear == nil || gear.GenesisTorpedoes == 0 || gear.AtomicDetonators == 0 {
		if g.bought {
			return agent.Done, nil
		}
		return g.buy(ctx, r)
	}
	p, ok := outsideFed(w)
	if !ok {
		return agent.Done, nil
	}
	if len(p) > 0 {
		_, err := r.Do(ctx, "move", map[string]any{"sector": p[len(p)-1]})
		return agent.Running, err
	}
	g.made++
	name := fmt.Sprintf("Dust %d", g.made)
	if made, err := makePlanet(ctx, r, name); !made || err != nil {
		return agent.Done, err
	}
	if err := landOn(ctx, r, &world.Planet{Name: name}); err != nil {
		return agent.Done, err
	}
	if _, err := r.Do(ctx, "destroy_planet", nil); err != nil {
		r.Do(ctx, "liftoff", nil)
		return agent.Done, err
	}
	_, err := r.Do(ctx, "info", nil) // the gear left
	r.Logf("planet bust %d: experience %d alignment %d", g.made, w.Experience(), w.Alignment())
	return agent.Running, err
}

// buy fetches the torpedoes and detonators for the day's planet busts.
func (g *PlanetBust) buy(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if g.loops == 0 {
		g.loops = bustLoops(w, r.P)
		if g.loops == 0 {
			return agent.Done, nil
		}
	}
	if here, st, err := goShop(ctx, r, "planet bust", w.StarDock()); !here {
		return st, err
	}
	g.bought = true
	r.Logf("planet bust: buying %d Genesis torpedoes and detonators (experience %d)", g.loops, w.Experience())
	n, err := acquire(ctx, r, "planet bust", bustGear(w, g.loops))
	if n == 0 || err != nil {
		return agent.Done, err
	}
	return agent.Running, nil
}

// stolen is the product sell-steal works: equipment pays most.
var stolen = []string{"equipment", "organics", "fuel_ore"}

// SellSteal is SSM: at a port that buys a product, sell it and steal
// it back, over and over; busted, move on to the next such port, until
// the turns or the nerve (busts) run out. With the last-steal backport
// (World.LastSteal) a second steal running at one port is a sure bust,
// so it works two adjacent ports instead, alternating (stealpair.go).
type SellSteal struct {
	Turns   int
	start   int
	port    int
	product string
	// pair is the two ports worked under last-steal, the nearer first;
	// port is the one of them it heads for.
	pair [2]int
	// skip is ports given up on today: no way there, or the port
	// would not trade or be robbed.
	skip map[int]bool
}

func (*SellSteal) Name() string { return "sell-steal" }

// maxBusts is the busts a rival takes in a day before it stops: one
// for a timid thief, more for a bold one.
func maxBusts(p agent.Persona) int { return max(1, agent.Scale(knobs.K.StealBusts, p.Boldness)) }

func (g *SellSteal) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if g.start == 0 {
		g.start = w.TurnsUsed() + 1
	}
	switch {
	case w.TurnsUsed()+1-g.start >= g.Turns, w.Turns() < 10:
		return agent.Done, nil
	case w.Crime.Busts >= maxBusts(r.P):
		r.Logf("sell-steal: busted %d times today, enough", w.Crime.Busts)
		return agent.Done, nil
	case !CanSteal(w, r.P):
		return agent.Done, nil
	}
	if w.LastSteal {
		if !g.pairStep(w, r) {
			return agent.Done, nil
		}
	} else if g.port == 0 || w.Busted[g.port] || g.skip[g.port] || w.Unsafe(g.port) {
		g.port, g.product = g.choose(w, g.skip)
		if g.port == 0 {
			r.Logf("sell-steal: no port to work")
			return agent.Done, nil
		}
		r.Logf("sell-steal: working %s at %d (stealing %d holds, experience %d, alignment %d)",
			g.product, g.port, stealHolds(w, r.P), w.Experience(), w.Alignment())
	}
	if w.Here != g.port {
		_, err := r.Do(ctx, "move", map[string]any{"sector": g.port})
		var f *agent.Failed
		if errors.As(err, &f) && f.Done.Reason != events.ReasonBlocked && f.Done.Reason != events.ReasonStopped {
			g.giveUp(r, f.Error()) // no way there today: try another
			return agent.Running, nil
		}
		return agent.Running, err
	}
	if w.Cargo(g.product) > 0 {
		_, err := r.Do(ctx, "trade", map[string]any{"sell": map[string]any{g.product: "all"}})
		return agent.Running, g.failed(r, err)
	}
	n := stealHolds(w, r.P)
	if e := w.Status.HoldsEmpty; e != nil {
		n = min(n, *e)
	}
	if n < knobs.K.StealMin {
		r.Logf("sell-steal: %d holds free, too few", n)
		return agent.Done, nil // other cargo aboard: trading will clear it
	}
	w.Crime.StoleAt = w.Here // the game remembers the try, bust or not
	_, err := r.Do(ctx, "steal", map[string]any{"product": g.product, "count": n})
	return agent.Running, g.failed(r, err)
}

// failed lets a bust or a refused trade pass (the next step moves on)
// and returns other errors for the brain's reflexes.
func (g *SellSteal) failed(r *agent.Rival, err error) error {
	var f *agent.Failed
	if err == nil || !errors.As(err, &f) {
		return err
	}
	switch f.Done.Reason {
	case events.ReasonBusted:
		r.Logf("sell-steal: busted at %d (holds %d, experience %d)", g.port, r.W.Holds(), r.W.Experience())
		r.W.Busted[g.port] = true // also when the notice was missed
		return nil
	case events.ReasonRefused:
		g.giveUp(r, f.Error()) // the port won't play: move on
		return nil
	}
	return err
}

// giveUp skips the port for the rest of the day.
func (g *SellSteal) giveUp(r *agent.Rival, why string) {
	r.Logf("sell-steal: giving up on %d: %s", g.port, why)
	if g.skip == nil {
		g.skip = map[int]bool{}
	}
	g.skip[g.port] = true
}

// choose is the nearest known port that buys a product worth stealing,
// best product first, never one that busted the rival, nor one in
// FedSpace (the Federation's own ports).
func (g *SellSteal) choose(w *world.World, skip map[int]bool) (int, string) {
	dist := w.Dist()
	best, bestProd, bestD := 0, "", 1<<30
	for _, prod := range stolen {
		for _, s := range w.SectorIDs() {
			d, ok := dist[s]
			if !ok || w.Busted[s] || skip[s] || w.Unsafe(s) || w.FedSpace(s) || !w.Buys(s, prod) {
				continue
			}
			if d < bestD {
				best, bestProd, bestD = s, prod, d
			}
		}
		if best != 0 {
			return best, bestProd
		}
	}
	return 0, ""
}
