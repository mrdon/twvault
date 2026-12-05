package goals

import (
	"context"
	"strings"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// terra is Sol's sector, where Terra gives colonists away.
const terra = 1

// colonistShare is how a planet's colonists are spread over fuel ore,
// organics and equipment, in percent: a level 2 citadel takes 500 fuel
// ore, 250 organics and 500 equipment in all, and a thousand colonists
// make 1/3, 1/7 and 1/13 of a unit a day of each, so equipment gets the
// most hands and the three come out about together.
var colonistShare = [3]int{20, 25, 55}

// WantColonize is the planet to take colonists to, or nil: the first of
// the rival's planets short of knobs.K.ColonistGoal, once its number is
// known. A ship with few empty holds isn't worth the trip.
func WantColonize(w *world.World) *world.Planet {
	if w.InPod() || w.Status.HoldsEmpty == nil || *w.Status.HoldsEmpty+colonistsAboard(w) < 15 {
		return nil
	}
	for _, p := range w.Estate.Planets {
		if p.Number > 0 && w.Now(p).Population() < knobs.K.ColonistGoal {
			return p
		}
	}
	return nil
}

func colonistsAboard(w *world.World) int {
	if w.Status.Colonists == nil {
		return 0
	}
	return *w.Status.Colonists
}

// Colonize is a trip: colonists from Terra, left on the planet by
// production group.
type Colonize struct {
	Planet *world.Planet
	left   bool
}

func (*Colonize) Name() string { return "colonize" }

func (c *Colonize) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w, p := r.W, c.Planet
	if c.left {
		if w.Landed() != nil {
			_, err := r.Do(ctx, "liftoff", nil)
			return agent.Done, err
		}
		return agent.Done, nil
	}
	if colonistsAboard(w) == 0 {
		if here, err := travel(ctx, r, terra); !here {
			return c.stuck(r, err)
		}
		if _, err := r.Do(ctx, "land", nil); err != nil {
			return agent.Done, err
		}
		d, err := r.Do(ctx, "planet", map[string]any{"take": map[string]any{"colonists": "max"}})
		if err != nil || d == nil || len(d.Moved) == 0 {
			r.Logf("colonize: no colonists: %v", err)
			return agent.Done, err
		}
		return agent.Running, nil
	}
	if here, err := travel(ctx, r, p.Sector); !here {
		return c.stuck(r, err)
	}
	if w.Landed() == nil {
		return agent.Running, landOn(ctx, r, p)
	}
	n := colonistsAboard(w)
	split := spread(w.Now(p), n)
	groups := map[string]any{}
	for g, k := range split {
		if k > 0 {
			groups[world.Products[g]] = k
		}
	}
	c.left = true
	d, err := r.Do(ctx, "planet", map[string]any{"leave": map[string]any{"colonists": groups}})
	if d != nil {
		r.Logf("colonize: %d colonists to %s: %v (had %d)", n, p.Name, split, w.Now(p).Population()-n)
	}
	if unsafe(err) {
		err = nil
	}
	return agent.Running, err
}

// stuck ends the trip when the way is shut.
func (c *Colonize) stuck(r *agent.Rival, err error) (agent.Status, error) {
	if agent.NoRoute(err) || unsafe(err) {
		r.Logf("colonize: %v", err)
		return agent.Done, nil
	}
	return agent.Running, err
}

// spread splits n colonists over the groups toward colonistShare of the
// planet's population after they land.
func spread(p world.Planet, n int) [3]int {
	total := p.Population() + n
	var out [3]int
	left := n
	for g := range out {
		want := max(0, total*colonistShare[g]/100-p.Colonists[g])
		out[g] = min(want, left)
		left -= out[g]
	}
	out[2] += left
	return out
}

// starShipPrice is the Imperial StarShip's (1.03d): only the
// commissioned may buy it (from alignment 500, the commission action).
const starShipPrice = 128600

// starShip says whether a ship class is the Imperial StarShip, which
// only the commissioned may buy.
func starShip(s events.ShipSpec) bool { return strings.Contains(s.Class, "Imperial StarShip") }

// mayBuy says whether the Shipyards would sell the rival a class: the
// Imperial StarShip only with a commission, and with
// knobs.K.StarShipSpare to spare (its holds carry colonists; the rest is
// a builder's money to keep working).
func mayBuy(w *world.World, s events.ShipSpec) bool {
	if !starShip(s) {
		return true
	}
	return w.Estate.Commissioned && w.Wealth() >= int64(s.Cost+knobs.K.StarShipSpare)
}

// builderHolds is the most holds a builder credits a ship with: it
// carries colonists, a hold each, as well as goods.
const builderHolds = 150

// builderScore is a builder's ship score: holds count further, so the
// Imperial StarShip (150 holds, 208 moves) beats the Merchant Freighter
// (60, 375) once it may buy one; the Colonial Transport's 250 holds
// don't make up for its 146 moves.
func builderScore(s events.ShipSpec) int { return min(s.MaxHolds, builderHolds) * s.MovesPerDay }
