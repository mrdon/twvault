package goals

import (
	"slices"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// What things cost, from one source for every purchase and every plan
// to save for one: what the rival last paid for one (World.Prices, from
// the game's own buy events, so a sysop's price changes count), else
// listPrice; a ship's price comes from the Shipyards' catalogue.

// listPrice is one of each item at 1.03d's shops before the rival has
// bought any: the Hardware Emporium's, measured (and matching the
// testdata captures), and guesses for a class 0 port's, whose holds get
// dearer the more a ship has (so that guess is padded).
var listPrice = map[string]int{
	"holds": 700, "fighters": 200, "shields": 200,
	"holo_scanner": 25000, "ether_probes": 3000, "photon_missiles": 40000, "cloaks": 25000,
	"genesis_torpedoes": 25000, "atomic_detonators": 15000, "transwarp": 50000, "planet_scanner": 30000,
}

// Price is what the rival expects one item to cost.
func Price(w *world.World, item string) int64 {
	if p := w.Prices[item]; p > 0 {
		return int64(p)
	}
	return int64(listPrice[item])
}

// costOf is what items cost at Price.
func costOf(w *world.World, items map[string]int) int64 {
	n := int64(0)
	for _, k := range sortedItems(items) {
		n += int64(items[k]) * Price(w, k)
	}
	return n
}

func sortedItems(items map[string]int) []string {
	out := make([]string, 0, len(items))
	for k := range items {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// stockStarShipPrice is the Imperial StarShip's in a stock 1.03d game,
// until the rival has read the catalogue.
const stockStarShipPrice = 128600

// starShipPrice is what the Imperial StarShip costs in this game.
func starShipPrice(w *world.World) int64 {
	if s, ok := starShipSpec(w); ok && s.Cost > 0 {
		return int64(s.Cost)
	}
	return stockStarShipPrice
}

// starShipSpec is the catalogue's Imperial StarShip, known by its class
// number: a game may rename it.
func starShipSpec(w *world.World) (events.ShipSpec, bool) {
	s, ok := w.Ships[world.StarShipClass]
	return s, ok && starShip(s)
}

// starShip says whether a catalogue entry is the Imperial StarShip,
// which only the commissioned may buy.
func starShip(s events.ShipSpec) bool { return s.Number == world.StarShipClass }
