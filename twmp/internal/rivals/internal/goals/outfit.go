package goals

import (
	"context"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// What the Hardware Emporium sells a merchant: a holo scanner, which
// shows the ports and danger next door for a turn, and ether probes,
// which map a route far off for no turns (prices.go).

// Outfitting is what the rival should buy at the Hardware Emporium now,
// by item, once the rival flies the best ship it means to: a ship's
// gear is lost with it at a trade-in.
func Outfitting(w *world.World, p agent.Persona) map[string]int {
	g, lim := w.Status.Gear, w.Status.ShipLimits
	if g == nil || lim == nil {
		return nil
	}
	out := map[string]int{}
	left := w.Wealth() - int64(knobs.K.OutfitSpare) - raceNeed(w, p) // the race's torpedoes and products first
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
	if holo := Price(w, "holo_scanner"); lim.HoloScanner && g.Scanner != "holo" && left >= holo {
		out["holo_scanner"] = 1
		left -= holo
	}
	price := Price(w, "ether_probes")
	if n := knobs.K.ProbesKept - g.EtherProbes; n > 0 && len(usable(w)) < knobs.K.PairsWanted && left >= int64(n)*price {
		out["ether_probes"] = n
	}
	// A hunter looks for ships with probes: they cost no turns. It
	// tops up once armed, when down to half a day's: the day's count
	// grows with its wealth, and a trip for one or two costs more turns
	// than they save.
	want := huntProbes(w, p)
	if n := want - g.EtherProbes; p.Hunts() && Armed(w) && 2*g.EtherProbes <= want && n > out["ether_probes"] && left >= int64(n)*price {
		out["ether_probes"] = n
	}
	stealthGear(w, p, out, left)
	return out
}

// WantOutfit says whether a trip to the StarDock's Emporium pays now.
func WantOutfit(w *world.World, p agent.Persona) bool {
	return w.StarDock() != 0 && len(Outfitting(w, p)) > 0
}

// WantCloakTrip says whether a trip to the Emporium for tonight's
// cloak pays now, whatever the day's outfit trips: the day's one trip
// is usually made poor, in the morning, and a high-turns day can end
// with most of a million aboard (production, December 2026: 919k and
// 804k uncloaked after a fast forward, one killed for it next session).
func WantCloakTrip(w *world.World, p agent.Persona) bool {
	return w.StarDock() != 0 && Outfitting(w, p)["cloaks"] > 0
}

// Outfit goes to the StarDock and buys what Outfitting says.
type Outfit struct{}

func (*Outfit) Name() string { return "outfit" }

func (*Outfit) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if len(Outfitting(w, r.P)) == 0 {
		return agent.Done, nil
	}
	if here, st, err := goShop(ctx, r, "outfit", w.StarDock()); !here {
		return st, err
	}
	_, err := acquire(ctx, r, "outfit", Outfitting(w, r.P))
	return agent.Done, err
}
