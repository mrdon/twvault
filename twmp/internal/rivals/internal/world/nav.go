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
}

// value ranks products: equipment pays best, then organics.
func value(p string) int { return slices.Index(Products, p) }

// Pairs lists every pair of adjacent known ports, warps both ways, where
// one sells what the other buys, best first: both ways loaded, then by
// the product's value, then by sector.
func (w *World) Pairs() []Pair {
	var out []Pair
	for _, a := range w.SectorIDs() {
		pa := w.Ports[a]
		if pa == nil || len(pa.Trade) != 3 || w.Busted[a] || w.Unsafe(a) {
			continue
		}
		for _, b := range w.Sectors[a].Warps {
			pb := w.Ports[b]
			if pb == nil || len(pb.Trade) != 3 || w.Busted[b] || w.Unsafe(b) || !slices.Contains(w.warps(b), a) {
				continue
			}
			var p Pair
			for i, prod := range Products {
				if pa.Trade[i] == 'S' && pb.Trade[i] == 'B' && (p.Product == "" || value(prod) > value(p.Product)) {
					p = Pair{Buy: a, Sell: b, Product: prod}
				}
			}
			if p.Product == "" {
				continue
			}
			for i, prod := range Products {
				if pb.Trade[i] == 'S' && pa.Trade[i] == 'B' && (p.Back == "" || value(prod) > value(p.Back)) {
					p.Back = prod
				}
			}
			out = append(out, p)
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

// warps are a sector's warps as displayed, or else those probes were
// seen to take from it.
func (w *World) warps(s int) []int {
	if sec := w.Sectors[s]; sec != nil && len(sec.Warps) > 0 {
		return sec.Warps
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
