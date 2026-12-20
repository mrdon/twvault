package assist

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// tradingPairs lists every two-way pair the player knows, not just the
// few the Pairs section has room for: where to pair trade. A one-way
// pair, or one whose warp back isn't known, wastes every other trip, so
// it is left out.
//
// Sorted by what the pair trades (equipment ⇄ organics, then equipment
// ⇄ fuel ore, then the rest), then hops to the nearer end, then the
// units it can trade now (most first, unknown last). The player asked
// for that order; it ranks by goods and stock, never by a profit figure
// (the helper has none, C9).
//
// A pair the helper can't trade now (a hazard, no route, a port low)
// comes after every one it can, so the few in view are ones to run. A
// pair with a busted port is listed and noted, not demoted: the player
// may still trade there (BustedPairs).
func (h *helper) tradingPairs() *Report {
	w := h.w
	hops := h.hopsFrom(w.Here)
	type row struct {
		p          world.Pair
		tier, near int
		units      int
		unitsKnown bool
	}
	var rows []row
	for _, p := range uniquePairs(w.BustedPairs(), hops) {
		if p.Back == "" {
			continue
		}
		units, ok := pairUnits(w, p)
		rows = append(rows, row{p, pairTier(p), min(hopsTo(hops, p.Buy), hopsTo(hops, p.Sell)), units, ok})
	}
	slices.SortStableFunc(rows, func(a, b row) int {
		known := func(r row) int {
			if r.unitsKnown {
				return 0
			}
			return 1
		}
		return cmp.Or(cmp.Compare(unworkable(h.pairTradable(a.p, a.near)), unworkable(h.pairTradable(b.p, b.near))),
			cmp.Compare(a.tier, b.tier), cmp.Compare(a.near, b.near),
			cmp.Compare(known(a), known(b)), cmp.Compare(b.units, a.units))
	})

	r := &Report{Title: "Trading pairs", Columns: []string{"Pair", "Trades", "Stock", "Units", "Hops", "Note"}}
	for _, x := range rows {
		p := x.p
		stock := reportPercent(w, p.Buy, p.Product) + " → " + reportPercent(w, p.Sell, p.Product) + ", " +
			reportPercent(w, p.Sell, p.Back) + " → " + reportPercent(w, p.Buy, p.Back)
		units := "?"
		if x.unitsKnown {
			units = num(x.units)
		}
		var notes []string
		for _, s := range []int{p.Buy, p.Sell} {
			if w.Busted[s] {
				note := fmt.Sprintf("busted at %d", s)
				if on := w.BustedOn[s]; on != "" {
					note += " " + on
				}
				notes = append(notes, note)
			}
		}
		if h.hazard(p.Buy) || h.hazard(p.Sell) {
			notes = append(notes, "avoided")
		}
		if low := h.lowTag(p); low != "" {
			notes = append(notes, strings.TrimPrefix(low, " · "))
		}
		for _, s := range []int{p.Buy, p.Sell} {
			if h.fedSpace(s) {
				notes = append(notes, fmt.Sprintf("%d in FedSpace", s))
			}
		}
		for _, s := range []int{p.Buy, p.Sell} {
			if n := h.sectorNote(s); n != "" {
				notes = append(notes, fmt.Sprintf("%d: %s", s, n))
			}
		}
		hopsCell := "?"
		if x.near != unreachable {
			hopsCell = fmt.Sprint(x.near)
		}
		r.Rows = append(r.Rows, strings.Join([]string{fmt.Sprintf("%d ⇄ %d", p.Buy, p.Sell),
			product(p.Product) + " ⇄ " + product(p.Back), stock, units, hopsCell, strings.Join(notes, ", ")}, "\t"))
	}
	return r
}

// pairTradable says whether a pair trade could run now: no hazard at
// either end, a route there (near is the hops to its nearer end) and
// neither port low.
func (h *helper) pairTradable(p world.Pair, near int) bool {
	return !h.hazard(p.Buy) && !h.hazard(p.Sell) && near != unreachable && h.lowTag(p) == ""
}

// pairTier ranks what a two-way pair trades: 0 equipment ⇄ organics, 1
// equipment ⇄ fuel ore, 2 the rest. world picks each way's most
// valuable product, so a pair that could trade several combinations is
// already at its best one.
func pairTier(p world.Pair) int {
	has := func(prod string) bool { return p.Product == prod || p.Back == prod }
	switch {
	case has("equipment") && has("organics"):
		return 0
	case has("equipment") && has("fuel_ore"):
		return 1
	}
	return 2
}

// pairUnits is what a two-way pair can trade now by the latest reports:
// each way, the fewer of what the seller has and the buyer wants; then
// the fewer of the two ways. ok is false while any amount is unknown.
func pairUnits(w *world.World, p world.Pair) (int, bool) {
	units := -1
	for _, way := range [][3]any{{p.Buy, p.Sell, p.Product}, {p.Sell, p.Buy, p.Back}} {
		from, to, prod := way[0].(int), way[1].(int), way[2].(string)
		a, okA := reportAmount(w, from, prod)
		b, okB := reportAmount(w, to, prod)
		if !okA || !okB {
			return 0, false
		}
		if n := min(a, b); units < 0 || n < units {
			units = n
		}
	}
	return units, true
}

// reportAmount is a port's amount of a product in its latest report:
// units on hand where it sells, units wanted where it buys.
func reportAmount(w *world.World, s int, prod string) (int, bool) {
	if p := w.Ports[s]; p != nil {
		for _, rp := range p.Report {
			if rp.Product == prod {
				return rp.Amount, true
			}
		}
	}
	return 0, false
}

// reportPercent is a port's percent of a product in its latest report,
// "?" before one: what the game showed, not a regrowth forecast.
func reportPercent(w *world.World, s int, prod string) string {
	if p := w.Ports[s]; p != nil {
		for _, rp := range p.Report {
			if rp.Product == prod {
				return fmt.Sprintf("%d%%", rp.Percent)
			}
		}
	}
	return "?"
}
