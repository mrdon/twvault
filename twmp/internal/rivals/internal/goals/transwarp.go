package goals

import (
	"context"
	"errors"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// The builder's Imperial StarShip stage, as a veteran plays it: trade
// pairs until there are planets and a commission, then buy the ISS and
// a TransWarp drive and live off the planets: colonists from Terra and
// the planets' products to market, a turn a jump where the autopilot
// takes one a hop. The game's rules for the drive are in
// world/transwarp.go (no jump into FedSpace, no blind jumps).

// drivePrice is the TransWarp drive at the Emporium (measured).
const drivePrice = 50000

// starShipStage says whether the rival goes for the ISS: a builder
// whose game is its planets. A hunter wants a warship; a careful
// vault-minded rival keeps its planet as a safe and needs no ISS.
func starShipStage(p agent.Persona) bool {
	return knobs.K.StarShipStage > 0 && Builder(p) && !p.Hunts()
}

// starShipFunds says whether the rival can afford the ISS stage: the
// ship and the drive with knobs.K.StarShipSpare to spare, counting the
// treasuries, which it draws on for this (WantDraw).
func starShipFunds(w *world.World) bool {
	return w.Wealth()+w.Treasuries() >= int64(starShipPrice+drivePrice+starShipHolds+knobs.K.StarShipSpare)
}

// starShipHolds is about what the ISS's holds cost past the 40 it comes
// with (110 holds at Sol: 235,000 in the seasons).
const starShipHolds = 235000

// starShipCash is what the Shipyards trip needs at hand (aboard or
// in the bank): the ship and drive, and working capital.
func starShipCash(w *world.World) int64 {
	return int64(starShipPrice+drivePrice) + working(w)
}

// wantStarShip says whether the ISS is the ship the rival should buy
// next: the stage is its game, it is commissioned and doesn't fly one.
//
// The planets come first: the ISS waits until the builder has the
// planets it wants and a citadel it trusts with its money, or the
// ship's price would hold up the second planet and the treasury.
func wantStarShip(w *world.World, p agent.Persona) bool {
	return starShipStage(p) && w.Estate.Commissioned && !world.StarShip(w.Status.ShipType) &&
		!w.InPod() && len(w.Ships) > 0 && starShipFunds(w) &&
		vault(w, p) != nil && len(w.Estate.Planets) >= maxPlanets(w, p)
}

// WantDraw is what to take from the treasury for the ISS, 0 for none:
// the ship is wanted and affordable, but its price is in the treasury.
func WantDraw(w *world.World, p agent.Persona) int64 {
	if !wantStarShip(w, p) || vault(w, p) == nil {
		return 0
	}
	if short := starShipCash(w) - w.Wealth(); short > 0 {
		return min(short, w.Now(vault(w, p)).Treasury)
	}
	return 0
}

// WantDrive says whether to buy a TransWarp drive for the ISS flown.
func WantDrive(w *world.World, p agent.Persona) bool {
	return starShipStage(p) && world.StarShip(w.Status.ShipType) && !w.Estate.Drive &&
		w.StarDock() != 0 && w.Wealth() >= int64(drivePrice)+working(w)
}

// Drive buys a TransWarp drive at the Emporium.
type Drive struct{}

func (*Drive) Name() string { return "drive" }

func (*Drive) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if here, err := travel(ctx, r, w.StarDock()); !here {
		if agent.NoRoute(err) || unsafe(err) {
			return agent.Done, nil
		}
		return agent.Running, err
	}
	if err := withdraw(ctx, r, drivePrice); err != nil {
		return agent.Done, err
	}
	d, err := r.Do(ctx, "buy", map[string]any{"items": map[string]any{"transwarp": 1}})
	if d != nil {
		r.Logf("drive: bought %v %s", bought(d.Bought), d.Error)
	}
	return agent.Done, declined(r, "drive", err)
}

// beaconTargets is where the rival wants its beacons: its planets, and
// the gate by Terra (world.Gate).
func beaconTargets(w *world.World) []int {
	var out []int
	for _, p := range w.Estate.Planets {
		if p.Number > 0 {
			out = append(out, p.Sector)
		}
	}
	if g := w.Gate(); g != 0 {
		out = append(out, g)
	}
	return out
}

// missingBeacon is the first beacon target without one, 0 for none.
func missingBeacon(w *world.World) int {
	for _, s := range beaconTargets(w) {
		if w.Beacon(s) == 0 && !w.FedSpace(s) && !w.Lane(s) && !w.Unsafe(s) {
			return s
		}
	}
	return 0
}

// WantBeacon says whether to set out a beacon: the drive is in, and a
// planet or the gate has none.
func WantBeacon(w *world.World) bool { return w.HasDrive() && missingBeacon(w) != 0 }

// Beacon buys fighters at Sol if the ship has too few, then leaves
// knobs.K.BeaconFighters in each beacon target without them.
type Beacon struct{ bought, placed bool }

func (*Beacon) Name() string { return "beacon" }

func (b *Beacon) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w, n := r.W, knobs.K.BeaconFighters
	if route, ok := w.NextLaneRoute(); ok {
		// Beacons on a lane die each night: chart them first (the
		// plotter costs no turns).
		return agent.Running, chartLane(ctx, r, route)
	}
	s := missingBeacon(w)
	if s == 0 || b.placed {
		return agent.Done, nil
	}
	if w.Fighters() < n {
		if b.bought {
			return agent.Done, nil // Sol wouldn't sell them
		}
		if here, err := travel(ctx, r, terra); !here {
			return beaconStuck(r, err)
		}
		b.bought = true
		d, err := r.Do(ctx, "buy", map[string]any{"items": map[string]any{"fighters": 3 * n}})
		if d != nil {
			r.Logf("beacon: bought %v", bought(d.Bought))
		}
		return agent.Running, declined(r, "beacon", err)
	}
	if here, err := travel(ctx, r, s); !here {
		return beaconStuck(r, err)
	}
	b.placed = true // one a trip: the next is the planner's call
	d, err := r.Do(ctx, "deploy", map[string]any{"item": "fighters", "count": n})
	if d != nil && d.OK {
		w.MarkBeacon(s, n)
		if s == w.Gate() {
			w.Estate.Gate = s
		}
		r.Logf("beacon: %d fighters in %d", n, s)
	} else if d != nil {
		r.Logf("beacon: %d: %s", s, d.Error)
	}
	return agent.Running, ignoreFailed(err)
}

func beaconStuck(r *agent.Rival, err error) (agent.Status, error) {
	if agent.NoRoute(err) || unsafe(err) {
		r.Logf("beacon: %v", err)
		return agent.Done, nil
	}
	return agent.Running, err
}

// jumpTarget is where to jump for a trip to s, 0 for no jump: s itself
// with a beacon there, or for FedSpace (Terra: colonists) the gate,
// when the jump saves turns over the autopilot and the fuel ore aboard
// covers it.
func jumpTarget(w *world.World, s int) int {
	if !w.HasDrive() || w.Here == s || w.Here == 0 {
		return 0
	}
	t, rest := s, 0
	if w.Beacon(s) == 0 {
		g := w.Gate()
		if !w.FedSpace(s) || g == 0 || w.Beacon(g) == 0 {
			return 0
		}
		t, rest = g, w.Hops(g, s)
	}
	hops, direct := w.Hops(w.Here, t), w.Hops(w.Here, s)
	if hops < knobs.K.JumpHops || rest < 0 || direct >= 0 && direct-(1+rest) < 2 {
		return 0 // no known way, or too near to be worth the fuel
	}
	if w.FuelAboard() < world.JumpFuel*hops {
		return 0
	}
	return t
}

// jump TransWarps toward s when jumpTarget finds a jump worth it. ok is
// whether it jumped; a jump that found no lock (fighters gone) forgets
// the beacon, and the caller warps by autopilot instead.
func jump(ctx context.Context, r *agent.Rival, s int) (bool, error) {
	w := r.W
	t := jumpTarget(w, s)
	if t == 0 {
		return false, nil
	}
	from, fuel := w.Here, w.FuelAboard()
	d, err := r.Do(ctx, "move", map[string]any{"sector": t, "transwarp": true})
	if d != nil && d.OK && w.Here == t {
		w.Jumps++
		r.Logf("jump: %d -> %d (for %d), %d fuel ore aboard before", from, t, s, fuel)
		return true, nil
	}
	var f *agent.Failed
	if errors.As(err, &f) && f.Done.Reason == events.ReasonRefused {
		r.Logf("jump: no lock on %d: beacon gone", t)
		w.DropBeacon(t)
		return false, nil
	}
	if errors.As(err, &f) && f.Done.Reason == events.ReasonStopped && w.Here == from {
		r.Logf("jump: %d -> %d: %s", from, t, f.Done.Error)
		return false, nil
	}
	return w.Here != from, err
}

// tripFuel is the fuel ore for a colonist round trip by TransWarp:
// from the planet to the gate, and from Terra back.
func tripFuel(w *world.World, p *world.Planet) int {
	g := w.Gate()
	if g == 0 || w.Beacon(g) == 0 || w.Beacon(p.Sector) == 0 {
		return 0
	}
	a, b := w.Hops(p.Sector, g), w.Hops(terra, p.Sector)
	if a < 0 || b < 0 {
		return 0
	}
	return world.JumpFuel * (a + b)
}

// refuel takes the fuel ore for the next round trip off the planet the
// rival is landed on (its colonists make it), as far as it has some.
func refuel(ctx context.Context, r *agent.Rival, p *world.Planet) error {
	w := r.W
	if !w.HasDrive() || w.Status.HoldsEmpty == nil {
		return nil
	}
	want := tripFuel(w, p)
	n := min(want-w.FuelAboard(), w.Now(p).Amount[0], *w.Status.HoldsEmpty)
	if n <= 0 {
		return nil
	}
	r.Logf("refuel: %d fuel ore from %s for the next trip (%d wanted, %d aboard)", n, p.Name, want, w.FuelAboard())
	_, err := r.Do(ctx, "planet", map[string]any{"take": map[string]any{"fuel_ore": n}})
	if unsafe(err) {
		err = nil
	}
	return err
}
