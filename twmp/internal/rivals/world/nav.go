package world

import "slices"

// Products in a port's trade string's order ("BBS": fuel ore, organics,
// equipment).
var Products = []string{"fuel_ore", "organics", "equipment"}

// Pair is two adjacent ports to trade between: buy Product at Buy and
// sell it next door at Sell. Back, if set, is a product to carry the
// other way (Sell sells it, Buy buys it): a round trip with full holds
// both ways.
type Pair struct {
	Buy, Sell int
	Product   string
	Back      string
	// Unsure: the warp back from Sell (or Buy) is not known (SeenPairs).
	Unsure bool
}

// value ranks products: equipment pays best, then organics.
func value(p string) int { return slices.Index(Products, p) }

// Pairs lists every pair of adjacent known ports, warps both ways, where
// one sells what the other buys, best first: both ways loaded, then by
// the product's value, then by sector.
func (w *World) Pairs() []Pair { return w.pairs(false, false) }

// SeenPairs is Pairs and also the pairs whose far port was seen only
// from afar (a holo scan): a warp to it is known, but not whether one
// comes back, since the scan doesn't list its warps. Those are Unsure.
func (w *World) SeenPairs() []Pair { return w.pairs(true, false) }

// BustedPairs is Pairs with busted ports kept: for a report that lists
// them as facts (a bust stops stealing there, not trading), never for
// choosing where to trade.
func (w *World) BustedPairs() []Pair { return w.pairs(false, true) }

func (w *World) pairs(unsure, busted bool) []Pair {
	skip := func(s int) bool { return w.Busted[s] && !busted || w.Unsafe(s) }
	var out []Pair
	for _, a := range w.SectorIDs() {
		pa := w.Ports[a]
		if pa == nil || len(pa.Trade) != 3 || skip(a) {
			continue
		}
		for _, b := range w.Sectors[a].Warps {
			pb := w.Ports[b]
			if pb == nil || len(pb.Trade) != 3 || skip(b) {
				continue
			}
			if slices.Contains(w.warps(b), a) {
				if p, ok := pairBetween(a, pa, b, pb); ok {
					out = append(out, p)
				}
				continue
			}
			if !unsure || w.WarpsKnown(b) == WarpsAll {
				continue // b's warps are known: one way only
			}
			// Unknown back: b is never iterated itself, so either way round.
			p, ok := pairBetween(a, pa, b, pb)
			if !ok {
				p, ok = pairBetween(b, pb, a, pa)
			}
			if ok {
				p.Unsure = true
				out = append(out, p)
			}
		}
	}
	slices.SortStableFunc(out, func(x, y Pair) int {
		if (x.Back != "") != (y.Back != "") {
			if x.Back != "" {
				return -1
			}
			return 1
		}
		return value(y.Product) - value(x.Product)
	})
	return out
}

// pairBetween is the pair buying at a and selling at b, ok false when
// b buys nothing a sells.
func pairBetween(a int, pa *PortInfo, b int, pb *PortInfo) (Pair, bool) {
	var p Pair
	for i, prod := range Products {
		if pa.Trade[i] == 'S' && pb.Trade[i] == 'B' && (p.Product == "" || value(prod) > value(p.Product)) {
			p = Pair{Buy: a, Sell: b, Product: prod}
		}
	}
	if p.Product == "" {
		return p, false
	}
	for i, prod := range Products {
		if pb.Trade[i] == 'S' && pa.Trade[i] == 'B' && (p.Back == "" || value(prod) > value(p.Back)) {
			p.Back = prod
		}
	}
	return p, true
}

// WarpKnowledge is how much of a sector's warps out are known.
type WarpKnowledge int

const (
	WarpsNone WarpKnowledge = iota // none
	// WarpsSome: seen in passing, a probe's route or a course through
	// it, or a holo scan from it (a holo scanned sector's own warps
	// stay unknown).
	WarpsSome
	WarpsAll // all: the sector was displayed with its warps
)

// WarpsKnown says how much of sector s's warps out are known.
func (w *World) WarpsKnown(s int) WarpKnowledge {
	switch {
	case w.Sectors[s] != nil && len(w.Sectors[s].Warps) > 0, len(w.Map[s]) > 0:
		return WarpsAll
	case len(w.Links[s]) > 0:
		return WarpsSome
	}
	return WarpsNone
}

// warps are a sector's warps as displayed, or else as the warp map has
// them, or else those probes were seen to take from it.
func (w *World) warps(s int) []int {
	if sec := w.Sectors[s]; sec != nil && len(sec.Warps) > 0 {
		return sec.Warps
	}
	if ws := w.Map[s]; len(ws) > 0 {
		return ws
	}
	return w.Links[s]
}

// Path returns the sectors to move through, in order, from here to the
// nearest sector for which want is true, over known warps (nil if none
// is reachable). Ties go to the lower sector, as warps are listed.
func (w *World) Path(want func(int) bool) []int {
	here := w.Here
	prev := map[int]int{here: here}
	queue := []int{here}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		if s != here && want(s) {
			var p []int
			for ; s != here; s = prev[s] {
				p = append([]int{s}, p...)
			}
			return p
		}
		ws := slices.Clone(w.warps(s))
		slices.Sort(ws)
		for _, n := range ws {
			if _, ok := prev[n]; !ok && !w.Unsafe(n) {
				prev[n] = s
				queue = append(queue, n)
			}
		}
	}
	return nil
}

// Unsafe reports whether the rival keeps out of a sector: the game
// avoids it, or someone else's mines or fighters were seen there,
// unless it dared to go in today; or it is Deadly, dared or not.
func (w *World) Unsafe(s int) bool {
	return (w.Avoids[s] || w.Danger[s]) && !w.Dared[s] || w.Deadly(s)
}

// StarDock is the StarDock's sector, 0 if not yet seen, up close or
// from afar: the game's autopilot finds the way to any sector.
func (w *World) StarDock() int {
	if w.Dock != 0 {
		return w.Dock
	}
	for _, id := range w.SectorIDs() {
		if p := w.Sectors[id].Port; p != nil && p.Class == 9 {
			return id
		}
	}
	for _, id := range sortedKeys(w.Scanned) {
		if p := w.Scanned[id].Port; p != nil && p.Class == 9 {
			return id
		}
	}
	return 0
}

// Seen reports whether the sector has been displayed.
func (w *World) Seen(s int) bool { return w.Sectors[s] != nil }

// Shop is the nearest known class 0 port (where holds, fighters and
// shields are sold) and the moves to it; ok false if none is known.
// Here counts, with no moves.
func (w *World) Shop() (sector int, path []int, ok bool) {
	isShop := func(s int) bool {
		sec := w.Sectors[s]
		return sec != nil && sec.Port != nil && sec.Port.Class == 0 && !sec.PortDestroyed
	}
	if isShop(w.Here) {
		return w.Here, nil, true
	}
	p := w.Path(isShop)
	if p == nil {
		return 0, nil, false
	}
	return p[len(p)-1], p, true
}

// Holds is the ship's cargo holds, 0 if unknown.
func (w *World) Holds() int {
	if w.Status.Holds == nil {
		return 0
	}
	return *w.Status.Holds
}

// MaxHolds is the most holds the ship's class can carry, 0 if unknown.
func (w *World) MaxHolds() int {
	if w.Status.ShipLimits == nil {
		return 0
	}
	return w.Status.ShipLimits.Holds
}

// AvoidList is the sectors the game avoids, in order.
func (w *World) AvoidList() []int { return sortedKeys(w.Avoids) }
