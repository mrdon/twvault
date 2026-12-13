package goals

import (
	"context"
	"strconv"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// A merchant values a ship by the goods it can move in a day: its holds
// times its moves a day, counting no more holds than a port fills in a
// dock (knobs.K.ScoreHolds). Past that, more holds sit empty and cost
// more each (a hold's price rises with the holds aboard), while every
// extra move is another dock: so a Merchant Freighter (60 holds, 375
// moves) out-earns a Colonial Transport (250 holds, 146 moves). It
// changes ship only for a clear gain, with what it has on hand and the
// least trade-in it expects (tradein.go), and enough left over to buy
// holds.
func score(s events.ShipSpec) int {
	h := s.MaxHolds
	if c := knobs.K.ScoreHolds; c > 0 {
		h = min(h, c)
	}
	return h * s.MovesPerDay
}

// worth is a ship's score to this rival now: shipScore (a hunter also
// weighs a ship's fighting, war.go), and under threat a careful rival
// marks down a ship that can't carry the fighters it wants
// (DefenceFighters), by its Caution tenths of the share it can't
// carry. A Freighter's 300 fighters against a threat of 1,500 make a
// very careful rival (9) prefer a StarMaster (5,000 fighters, ~11%
// less trade); a merchant (4) keeps its Freighter, as UpgradeGain asks
// a clear gain to change.
//
// A rich rival that knows it is hunted (richFighters, cloak.go) wants
// an army aboard, not a share of one: a ship that can't carry it is
// marked down in proportion, so it flies a StarMaster (70 holds, 333
// moves, 5,000 fighters, 1,000 shields: ~89% of a Freighter's trade)
// rather than a Freighter (300 fighters) a hunter takes for free.
//
// On a day it buys experience (veteran.go) a trader judges ships by
// the planet busts they make in a day instead; a hunter keeps judging
// them as warships, as its fighters are its trade.
func worth(w *world.World, p agent.Persona, s events.ShipSpec) int {
	if !p.Hunts() && WantExperience(w, p) {
		return bustScore(s) // a day of planet busts (veteran.go)
	}
	sc := shipScore(w, p, s)
	if p.Hunts() {
		sc = shortOfQuarry(w, p, s, sc)
	}
	if army := richFighters(w, p); army > s.MaxFighters {
		sc = sc * s.MaxFighters / army
	}
	sc = realmShip(w, p, s, sc) // realm.go
	m, _ := menace(w, p)
	c := p.Caution()
	want := m * c / 10
	if want <= 0 || s.MaxFighters >= want {
		return sc
	}
	short := want - s.MaxFighters
	return sc * (10*want - c*short) / (10 * want)
}

// CurrentShip is the catalogue's entry for the rival's ship, matched by
// its type ("Atomo Ind Merchant Cruiser" is a Merchant Cruiser).
func CurrentShip(w *world.World) (events.ShipSpec, bool) { return w.ShipClass(w.Status.ShipType) }

func sortedShips(w *world.World) []int {
	var out []int
	for n := 1; len(out) < len(w.Ships) && n < 1000; n++ {
		if _, ok := w.Ships[n]; ok {
			out = append(out, n)
		}
	}
	return out
}

// NextShip is the ship the rival should buy now, if any, judged by
// worth: the best upgrade it can pay for (shipCash) with its wealth and
// the trade-in. An escape pod that can't keep its reserve takes the
// best ship it can pay for at all: any ship out-earns a pod, and Carl,
// podded with 25 credits, still had 1,027 left after a Scout Marauder
// to fill its holds.
func NextShip(w *world.World, p agent.Persona) (events.ShipSpec, bool) {
	if w.NoShipyards || len(w.Ships) == 0 {
		return events.ShipSpec{}, false
	}
	cur, reserve := flown(w, p)
	s, ok := nextShip(w, p, cur, reserve)
	if !ok && w.InPod() {
		s, ok = nextShip(w, p, cur, 0)
	}
	return s, ok
}

func nextShip(w *world.World, p agent.Persona, cur, reserve int) (events.ShipSpec, bool) {
	money := purse(w)
	var best events.ShipSpec
	for _, n := range sortedShips(w) {
		s := w.Ships[n]
		if !upgrade(w, p, s, cur) || shipCash(w, s, reserve) > money || !mayBuy(w, p, s) {
			continue
		}
		if best.Class == "" || worth(w, p, s) > worth(w, p, best) {
			best = s
		}
	}
	return best, best.Class != ""
}

// flown is the worth of the ship the rival flies and the reserve a
// purchase leaves: an escape pod (or a ship not in the catalogue) is
// worth nothing, and takes any ship it can (knobs.K.PodReserve).
func flown(w *world.World, p agent.Persona) (cur, reserve int) {
	if s, ok := CurrentShip(w); ok {
		return worth(w, p, s), knobs.K.UpgradeReserve
	}
	return 0, knobs.K.PodReserve
}

// upgrade says whether s would be the rival's next ship, money aside: a
// clear gain by worth, one the Shipyards sell it (the Imperial StarShip
// only to the commissioned, and to a builder only once its planets
// come first: starShipNext), and no step down for a hunter's army.
// NextShip, BestShip and UpgradeCost all judge by it, so the
// Strategist never saves for a ship the Shipyards errand won't buy.
func upgrade(w *world.World, p agent.Persona, s events.ShipSpec, cur int) bool {
	if s.Class == "" || w.Refused[s.Class] || worth(w, p, s)*10 <= cur*knobs.K.UpgradeGain || dropsArmy(w, p, s) {
		return false
	}
	if !starShip(s) {
		return true
	}
	if knobs.K.StarShipStage > 0 {
		return starShipNext(w, p)
	}
	return w.Estate.Commissioned
}

// shipCash is the wealth (aboard and banked) a purchase of s takes: its
// price and the reserve; for the Imperial StarShip, its holds and the
// builder's working money too (knobs.K.StarShipSpare; in the ISS stage
// the drive as well, starShipCash).
func shipCash(w *world.World, s events.ShipSpec, reserve int) int64 {
	n := int64(s.Cost + reserve)
	if !starShip(s) {
		return n
	}
	if knobs.K.StarShipStage > 0 {
		return max(n, starShipCash(w))
	}
	return max(n, int64(s.Cost+knobs.K.StarShipSpare))
}

// mayBuy is what upgrade leaves out of a purchase that shipCash
// doesn't cover: the ISS stage counts the treasuries too, which the
// rival draws on for the ship (WantDraw).
func mayBuy(w *world.World, p agent.Persona, s events.ShipSpec) bool {
	return !starShip(s) || knobs.K.StarShipStage == 0 || starShipFunds(w)
}

// dropsArmy says whether a ship would be a step down for an armed
// hunter: it carries fewer fighters than the ship it flies. Fighters
// go with the old ship (a StarMaster's 4,121 fetched a 93,707
// trade-in), and without this a pirate bought a BattleShip for a
// guarded thief, filled it (800,000) and traded it back the next day
// for a StarMaster when the thief was seen unguarded.
func dropsArmy(w *world.World, p agent.Persona, s events.ShipSpec) bool {
	cur, ok := CurrentShip(w)
	return p.Hunts() && ok && !w.InPod() && s.MaxFighters < cur.MaxFighters && w.Fighters() >= armyFloor(p)
}

// BestShip says whether the rival flies the best ship it knows of for
// its persona, so savings can go to gear: false while the catalogue is
// unread.
func BestShip(w *world.World, p agent.Persona) bool {
	cur, ok := CurrentShip(w)
	if !ok {
		return w.NoShipyards
	}
	for _, n := range sortedShips(w) {
		if s := w.Ships[n]; upgrade(w, p, s, worth(w, p, cur)) && mayBuy(w, p, s) && shipAffordable(w, s) {
			return false
		}
	}
	return true
}

// shipAffordable is BestShip's money test: it saves for any ship it
// may buy, but the Imperial StarShip only counts once its price is in
// reach (a builder's ISS is a stage, not a saving goal for gear).
func shipAffordable(w *world.World, s events.ShipSpec) bool {
	return !starShip(s) || shipCash(w, s, 0) <= purse(w)
}

// WantShipyard says whether a trip to the StarDock's Shipyards pays now:
// to read the catalogue, or to buy a better ship.
func WantShipyard(w *world.World, p agent.Persona) bool {
	if w.NoShipyards || w.StarDock() == 0 {
		return false
	}
	if len(w.Ships) == 0 {
		// An escape pod reads it at once: a cheap ship pays for itself
		// in a day or two over the pod's one hold.
		return w.Wealth() >= int64(knobs.K.SpecsWorthAt) || w.InPod()
	}
	_, ok := NextShip(w, p)
	return ok
}

// Shipyard goes to the StarDock, reads the catalogue if it hasn't, and
// trades the ship in for the best one NextShip finds.
type Shipyard struct{}

func (*Shipyard) Name() string { return "shipyard" }

func (*Shipyard) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if here, st, err := goShop(ctx, r, "shipyard", w.StarDock()); !here {
		return st, err
	}
	if len(w.Ships) == 0 {
		d, err := r.Do(ctx, "ship_specs", nil)
		if d != nil && !d.OK && d.Reason == events.ReasonRefused {
			r.Logf("shipyard: %s", d.Error)
			w.NoShipyards = true
			return agent.Done, nil
		}
		if err != nil || len(w.Ships) == 0 {
			return agent.Done, err
		}
		r.Logf("shipyard: read the catalogue, %d ships", len(w.Ships))
	}
	s, ok := NextShip(w, r.P)
	if !ok {
		return agent.Done, nil
	}
	// withdraw draws working capital too: the reserve NextShip kept is
	// in the bank, and a rival left with only the trade-in aboard spends
	// it on holds and can't fill them.
	if err := withdraw(ctx, r, max(0, int64(s.Cost)-TradeIn(w))); err != nil {
		return agent.Done, err
	}
	d, err := r.Do(ctx, "buy_ship", map[string]any{"ship": strconv.Itoa(s.Number), "name": r.Ship})
	if d != nil && d.Ship != nil {
		r.Logf("shipyard: bought a %s for %d (trade-in %d)", d.Ship.Class, d.Ship.Cost, d.Ship.TradeIn)
	} else if d != nil {
		r.Logf("shipyard: no %s: %s", s.Class, d.Error)
		if d.Reason == events.ReasonCredits && err != nil {
			// The trade-in was less than expected: a cheaper class
			// may still do, asked on the same visit.
			if w.Refused == nil {
				w.Refused = map[string]bool{}
			}
			w.Refused[s.Class] = true
			return agent.Running, refresh(ctx, r, nil)
		}
		if d.Reason == events.ReasonRefused {
			// Retrying the same class would be refused again all day
			// (each a failure, until the day gives up).
			if w.Refused == nil {
				w.Refused = map[string]bool{}
			}
			w.Refused[s.Class] = true
			err = nil
		}
	}
	return agent.Done, refresh(ctx, r, err)
}

// Scout looks for the StarDock until it is found or Turns are spent.
// It sends the autopilot to a far sector nothing is known of: the
// autopilot shows every sector on the way, so a long trip into unknown
// space sees far more new sectors per turn than stepping to the nearest
// unknown one, which keeps doubling back through known space.
type Scout struct {
	Turns int

	start  int // turns left when scouting began
	target int
}

func (*Scout) Name() string { return "scout" }

func (g *Scout) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if g.start == 0 {
		g.start = w.Turns()
	}
	if w.StarDock() != 0 {
		r.Logf("scout: found the StarDock in %d", w.StarDock())
		return agent.Done, nil
	}
	if g.start-w.Turns() >= g.Turns {
		return agent.Done, nil
	}
	if w.WantHolo() {
		_, err := r.Do(ctx, "scan", map[string]any{"kind": "holo"})
		if err != nil {
			w.MarkHolo()
		}
		return agent.Running, err
	}
	if g.target == 0 || w.Seen(g.target) || w.Unsafe(g.target) {
		g.target = w.ProbeTarget(r.Rand.IntN)
		if g.target == 0 {
			ok, err := explore(ctx, r, nil) // too little known to aim far
			if !ok {
				return agent.Done, nil
			}
			return agent.Running, err
		}
	}
	d, err := r.Do(ctx, "move", map[string]any{"sector": g.target})
	if d != nil && !d.OK && d.Reason != events.ReasonStopped {
		g.target = 0 // no way there: aim elsewhere
	}
	return agent.Running, err
}

// WantScout says whether finding the StarDock is worth turns now.
func WantScout(w *world.World) bool {
	return !w.NoShipyards && w.StarDock() == 0 && w.Wealth() >= int64(knobs.K.ScoutAt)
}
