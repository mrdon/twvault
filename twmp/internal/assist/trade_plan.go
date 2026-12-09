package assist

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// tradePlan is what trading at the port here can do: "Trade at this
// port" shows at every trading port (classes 1-8), and when it can do
// nothing its detail says why and running it says so without docking,
// so no turn goes on a dock that trades nothing.
type tradePlan struct {
	sell            []string // aboard and bought here
	buys            []string // sold here and affordable, cheapest first
	load            string   // the default to fill the holds with; "" none
	room            int      // holds free once sold, -1 unknown
	why             string   // why nothing can be done, terse; "" when something can
	where           string   // "412 buys, 3 hops", for cargo it won't take
	more, whereMore string   // why and where, in full, for a hover
}

// planTrade is what the port at s can trade with the ship as it is.
func (h *helper) planTrade(s int) tradePlan {
	w := h.w
	var pl tradePlan
	pl.sell, pl.room = h.sellable(s)
	for _, p := range world.Products {
		if w.Sells(s, p) && h.affordable(s, p) {
			pl.buys = append(pl.buys, p)
		}
	}
	if pl.room != 0 && len(pl.buys) > 0 {
		// The dearest it sells that the credits reach: what pays most
		// a hold (Trade → a pair's port carries what the pair wants).
		pl.load = pl.buys[len(pl.buys)-1]
	}
	var stuck []string // aboard, not bought here
	for _, p := range world.Products {
		if h.self.Cargo(p) > 0 && !w.Buys(s, p) {
			stuck = append(stuck, p)
		}
	}
	pl.where, pl.whereMore = h.nearestBuyer(s, stuck)
	if len(pl.sell) > 0 || pl.load != "" {
		return pl
	}
	sells := slices.ContainsFunc(world.Products, func(p string) bool { return w.Sells(s, p) })
	switch {
	case pl.room == 0 && len(stuck) > 0:
		pl.why = "holds full: " + names(stuck) + " not bought"
		pl.more = "Your holds are full of " + names(stuck) + " and this port doesn't buy " + them(stuck) + "."
	case pl.room == 0 && h.self.Status.Colonists != nil && *h.self.Status.Colonists > 0:
		pl.why = "holds full: colonists"
		pl.more = "Your holds are full of colonists: drop them at a planet first."
	case pl.room == 0:
		pl.why = "no empty holds"
		pl.more = "No empty holds to buy into."
	case !sells:
		pl.why = "nothing to sell"
		pl.more = "This port only buys, and you carry nothing it buys."
		if len(stuck) > 0 {
			pl.why = names(stuck) + " not bought"
			pl.more = "This port only buys, and not the " + names(stuck) + " you carry."
		}
	default:
		pl.why = fmt.Sprintf("%s cr: can't buy", num(int(w.Credits())))
		pl.more = fmt.Sprintf("%s credits won't buy a unit of anything this port sells.", num(int(w.Credits())))
	}
	if pl.where != "" {
		pl.why += "; " + pl.where
		pl.more += " " + pl.whereMore
	}
	return pl
}

// affordable says whether the credits aboard buy at least one unit of
// a product at the port at s: the price it last asked there, else what
// a unit costs at its last report (how full it is) or, unreported, the
// cheapest a unit goes for. Not less the haggle: the game sizes the
// most you can buy at its asking price (QA: 6 credits, Fuel Ore at 7,
// docked, offered 0, a turn gone). Credits unknown is no reason to
// refuse.
func (h *helper) affordable(s int, p string) bool {
	if h.self.Status.Credits == nil {
		return true
	}
	return h.w.Credits() >= int64(h.unitPrice(s, p))
}

// unitPrice is what a unit of p is asked at the port at s, as above.
func (h *helper) unitPrice(s int, p string) int {
	if n := h.asks[s][p]; n > 0 {
		return n
	}
	percent := 100
	if pi := h.w.Ports[s]; pi != nil {
		for _, r := range pi.Report {
			if r.Product == p {
				percent = r.Percent
			}
		}
	}
	return world.UnitCost(p, percent)
}

// askedPrice keeps a port's first asking price for a buy, a unit's
// worth rounded up.
func (h *helper) askedPrice(t *events.Trade) {
	if t.Side != "buy" || t.Step != events.TradeOffer || t.Price == nil || t.Quantity == nil || *t.Quantity <= 0 ||
		t.Counter != nil {
		return
	}
	s := h.w.Here
	if t.Sector != nil {
		s = *t.Sector
	}
	if h.asks == nil {
		h.asks = map[int]map[string]int{}
	}
	if h.asks[s] == nil {
		h.asks[s] = map[string]int{}
	}
	q := int64(*t.Quantity)
	h.asks[s][t.Product] = int((*t.Price + q - 1) / q)
}

// nearestBuyer is the nearest known port, out of hazards, that buys
// one of the products, said tersely ("412 buys, 3 hops") and in full;
// "" if none or no products.
func (h *helper) nearestBuyer(s int, ps []string) (string, string) {
	if len(ps) == 0 {
		return "", ""
	}
	hops := h.hopsFrom(s)
	best, bestHops := 0, unreachable
	// In sector order: a tie in hops goes to the lower sector, the same
	// every time (QA: the detail named 362, the note 410).
	for _, t := range sortedSectors(h.w.Ports) {
		n := hopsTo(hops, t)
		if t == s || n >= bestHops || h.hazard(t) {
			continue
		}
		if slices.ContainsFunc(ps, func(p string) bool { return h.w.Buys(t, p) }) {
			best, bestHops = t, n
		}
	}
	if best == 0 {
		return "", ""
	}
	return fmt.Sprintf("%d buys, %s", best, plural(bestHops, "hop")),
		fmt.Sprintf("The nearest port that buys it: %d, %s.", best, plural(bestHops, "hop"))
}

func names(ps []string) string {
	var out []string
	for _, p := range ps {
		out = append(out, product(p))
	}
	return strings.Join(out, " and ")
}

func them(ps []string) string {
	if len(ps) > 1 {
		return "them"
	}
	return "it"
}
