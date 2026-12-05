package goals

import (
	"context"
	"fmt"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"slices"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// What the Hardware Emporium sells a merchant: a holo scanner (25,000
// in 1.03d), which shows the ports and danger next door for a turn, and
// ether probes, which map a route far off for no turns.
const (
	holoPrice  = 25000
	probePrice = 3000 // a guess until one is bought
)

// Outfitting is what the rival should buy at the Hardware Emporium now,
// by item, once the rival flies the best ship it means to: a ship's
// gear is lost with it at a trade-in.
func Outfitting(w *world.World, p agent.Persona) map[string]int {
	g, lim := w.Status.Gear, w.Status.ShipLimits
	if g == nil || lim == nil {
		return nil
	}
	out := map[string]int{}
	left := w.Wealth() - int64(knobs.K.OutfitSpare)
	if w.Holds() < lim.Holds/2 || !BestShip(w, p) {
		// Holds still pay better, or gear would go with this ship at a
		// trade-in: buy it for the last one. Tonight's cloak can't
		// wait, though: the cash aboard is at risk now.
		if cloaksToBuy(w, p, left) > 0 {
			out["cloaks"] = 1
			return out
		}
		return nil
	}
	if lim.HoloScanner && g.Scanner != "holo" && left >= holoPrice {
		out["holo_scanner"] = 1
		left -= holoPrice
	}
	price := int64(probePrice)
	if p := w.Prices["ether_probes"]; p > 0 {
		price = int64(p)
	}
	if n := knobs.K.ProbesKept - g.EtherProbes; n > 0 && len(usable(w)) < knobs.K.PairsWanted && left >= int64(n)*price {
		out["ether_probes"] = n
	}
	// A hunter looks for ships along the trade lanes with probes: they
	// cost no turns.
	if n := huntProbes(w) - g.EtherProbes; p.Hunts() && n > out["ether_probes"] && left >= int64(n)*price {
		out["ether_probes"] = n
	}
	stealthGear(w, p, out, left)
	return out
}

// WantOutfit says whether a trip to the StarDock's Emporium pays now.
func WantOutfit(w *world.World, p agent.Persona) bool {
	return w.StarDock() != 0 && len(Outfitting(w, p)) > 0
}

// Outfit goes to the StarDock and buys what Outfitting says.
type Outfit struct{}

func (*Outfit) Name() string { return "outfit" }

func (*Outfit) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	dock := w.StarDock()
	want := Outfitting(w, r.P)
	if dock == 0 || w.Unsafe(dock) || len(want) == 0 {
		return agent.Done, nil
	}
	if w.Here != dock {
		_, err := r.Do(ctx, "move", map[string]any{"sector": dock})
		if agent.NoRoute(err) {
			r.Logf("outfit: %v", err)
			return agent.Done, nil // no way there today
		}
		return agent.Running, err
	}
	items := map[string]any{}
	var names []string
	cost := int64(0)
	for k, v := range want {
		items[k] = v
		names = append(names, fmt.Sprintf("%s %d", k, v))
		cost += int64(v) * map[string]int64{"holo_scanner": holoPrice, "cloaks": cloakPrice, "photon_missiles": photonPrice}[k]
		if k == "ether_probes" {
			cost += int64(v) * probePrice
		}
	}
	slices.Sort(names)
	if err := withdraw(ctx, r, cost+1000); err != nil {
		return agent.Done, err
	}
	d, err := r.Do(ctx, "buy", map[string]any{"items": items})
	if d != nil {
		r.Logf("outfit: asked %v, bought %v", names, bought(d.Bought))
	}
	err = declined(r, "outfit", err)
	if _, ierr := r.Do(ctx, "info", nil); ierr != nil && err == nil {
		err = ierr
	}
	return agent.Done, err
}
