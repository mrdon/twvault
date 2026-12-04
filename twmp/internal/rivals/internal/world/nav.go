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
		if pa == nil || len(pa.Trade) != 3 || w.Busted[a] {
			continue
		}
		for _, b := range w.Sectors[a].Warps {
			pb := w.Ports[b]
			if pb == nil || len(pb.Trade) != 3 || w.Busted[b] || !slices.Contains(w.warps(b), a) {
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

func (w *World) warps(s int) []int {
	if sec := w.Sectors[s]; sec != nil {
		return sec.Warps
	}
	return nil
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
			if _, ok := prev[n]; !ok {
				prev[n] = s
				queue = append(queue, n)
			}
		}
	}
	return nil
}

// Seen reports whether the sector has been displayed.
func (w *World) Seen(s int) bool { return w.Sectors[s] != nil }
