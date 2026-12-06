package goals

import (
	"context"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// In the ISS stage a builder lives off its planets: what their
// colonists make, beyond what the next citadel level and the jumps
// need, goes to the nearest port that buys it. Equipment is worth most
// a unit, then organics, then fuel ore.

// sellOrder is the products by value, most first (indexes of
// world.Products).
var sellOrder = []int{2, 1, 0}

// keep is what of a product a planet keeps: the next citadel level's
// need, and fuel ore for the jumps.
func keep(w *world.World, p *world.Planet, n world.Planet, g int) int {
	k := 0
	if need, ok := citadelNeed[n.Citadel+1]; ok {
		k = need[g+1]
	}
	if g == 0 && w.HasDrive() {
		k += jumpStock
	}
	if g == 0 {
		k = max(k, cannonKeep(w, p)) // the cannon's (fortress.go)
	}
	return k
}

// surplus is the planet and product with the most to sell, by value
// order, and how much; nil when nothing reaches knobs.K.SellMin.
func surplus(w *world.World) (*world.Planet, int, int) {
	for _, g := range sellOrder {
		for _, p := range w.Estate.Planets {
			if p.Number == 0 {
				continue
			}
			n := w.Now(p)
			if s := n.Amount[g] - keep(w, p, n, g); s >= knobs.K.SellMin {
				return p, g, s
			}
		}
	}
	return nil, 0, 0
}

// WantSell says whether to take a planet's surplus to market: the
// rival is in the ISS stage with its drive, the holds are mostly
// empty, and a known port buys the product.
func WantSell(w *world.World, p agent.Persona) bool {
	if !starShipStage(p) || !w.HasDrive() || w.Status.HoldsEmpty == nil || *w.Status.HoldsEmpty < knobs.K.SellMin/2 {
		return false
	}
	pl, g, _ := surplus(w)
	if pl == nil {
		return false
	}
	prod := world.Products[g]
	return w.Buys(pl.Sector, prod) || w.Path(func(s int) bool { return w.Buys(s, prod) }) != nil
}

// Sell takes a planet's surplus aboard and sells it at the nearest port
// that buys it.
type Sell struct {
	planet *world.Planet
	prod   string
	taken  bool
	tries  int
}

func (*Sell) Name() string { return "sell" }

func (s *Sell) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if s.tries++; s.tries > maxTripSteps {
		r.Logf("sell: gave up after %d steps in %d", s.tries-1, w.Here)
		return agent.Done, nil
	}
	if !s.taken {
		p, g, n := surplus(w)
		if p == nil {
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
		s.planet, s.prod, s.taken = p, world.Products[g], true
		n = min(n, *w.Status.HoldsEmpty)
		_, err := r.Do(ctx, "planet", map[string]any{"take": map[string]any{s.prod: n}})
		if err = ignoreFailed(err); err != nil {
			return agent.Done, err
		}
		if _, err := r.Do(ctx, "liftoff", nil); err != nil {
			return agent.Done, err
		}
		if w.Cargo(s.prod) == 0 {
			return agent.Done, nil
		}
		return agent.Running, nil
	}
	if w.Cargo(s.prod) == 0 {
		return agent.Done, nil
	}
	if !w.Buys(w.Here, s.prod) {
		path := w.Path(func(n int) bool { return w.Buys(n, s.prod) })
		if path == nil {
			return agent.Done, nil // trading sells it when it can
		}
		_, err := r.Do(ctx, "move", map[string]any{"sector": path[len(path)-1]})
		if agent.NoRoute(err) || unsafe(err) {
			return agent.Done, nil
		}
		return agent.Running, err
	}
	d, err := r.Do(ctx, "trade", map[string]any{"sell": map[string]any{s.prod: "all"}})
	if d != nil {
		var got int64
		for _, t := range d.Trades {
			if t.Side == "sell" {
				got += int64(t.Price)
			}
		}
		w.Estate.Sales += got
		r.Logf("sell: %s from %s: %s", s.prod, s.planet.Name, tradesText(d.Trades))
	}
	return agent.Done, ignoreFailed(err)
}
