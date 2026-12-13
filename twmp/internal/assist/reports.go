package assist

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// Reports are facts from the notebook, sorted by hops: none says which
// is best. Only sectors the game displayed (or plotted) appear.

// path shows the route to a sector. From the warps known it is shown at
// once; otherwise the game's computer plots it (no turns), and the
// course it shows teaches the notebook its warps.
func (h *helper) path(to int) errand {
	if r := h.route(h.w.Here, to); r != nil {
		h.report = pathReport(to, r)
		return nil
	}
	return &plot{to: to}
}

func pathReport(to int, r []int) *Report {
	var s []string
	for _, n := range r {
		s = append(s, fmt.Sprint(n))
	}
	return &Report{Title: fmt.Sprintf("Path to %d", to),
		Rows: []string{fmt.Sprintf("%s (%s)", strings.Join(s, " > "), plural(len(r)-1, "hop"))}}
}

// plot asks the game's course plotter for a route.
type plot struct {
	running
	to int
}

func (e *plot) label() string  { return fmt.Sprintf("Plotting to %d", e.to) }
func (*plot) progress() string { return "" }

func (e *plot) next(h *helper, d *events.Done) (step, end) {
	switch {
	case d == nil:
		return step{"plot", map[string]any{"to": e.to}}, end{}
	case d.OK && len(d.Path) > 1:
		h.report = pathReport(e.to, d.Path)
		return step{}, end{kind: NoteDone}
	}
	return step{}, fail(fmt.Sprintf("No route to %d.", e.to))
}

// portsReport lists the ports seen, with what each trades and the last
// report's amounts.
func (h *helper) portsReport() *Report {
	w := h.w
	hops := h.hopsFrom(w.Here)
	var ports []*world.PortInfo
	for _, s := range w.SectorIDs() {
		if p := w.Ports[s]; p != nil && len(p.Trade) == 3 {
			ports = append(ports, p)
		}
	}
	slices.SortStableFunc(ports, func(a, b *world.PortInfo) int {
		return cmp.Or(cmp.Compare(hopsTo(hops, a.Sector), hopsTo(hops, b.Sector)), cmp.Compare(a.Sector, b.Sector))
	})
	r := &Report{Title: "Ports",
		Columns: []string{"Sector", "Port", "Class", "Trades", "Fuel Ore", "Organics", "Equipment", "Seen", "Hops", "Note"}}
	for _, p := range ports {
		cells := []string{fmt.Sprint(p.Sector), p.Name, fmt.Sprint(p.Class), p.Trade}
		for i, prod := range world.Products {
			c := p.Trade[i : i+1]
			for _, rp := range p.Report {
				if rp.Product == prod {
					c += fmt.Sprintf(" %d %d%%", rp.Amount, rp.Percent)
				}
			}
			cells = append(cells, c)
		}
		seen := ""
		if len(p.Report) > 0 {
			seen = cmp.Or(p.ReportDate, "yes")
		}
		cells = append(cells, seen, hopsText(hops, p.Sector), h.sectorNote(p.Sector))
		r.Rows = append(r.Rows, strings.Join(cells, "\t"))
	}
	return r
}

func hopsText(hops map[int]int, s int) string {
	if n := hopsTo(hops, s); n != unreachable {
		return fmt.Sprint(n)
	}
	return "?"
}

// deadEnds lists the hideouts the known map shows: dead ends, the
// tunnels leading to them, bubbles (pockets behind one entrance) and
// one-way warps, deepest first: a hideout's depth is the warps from
// where it meets the rest of the map to its far end (a dead end with no
// tunnel is 1; a one-way warp has none and comes last). Then by hops.
func (h *helper) deadEnds() *Report {
	w := h.w
	hops := h.hopsFrom(w.Here)
	type row struct {
		at, depth int
		kind      int // order of kinds at the same depth and hops
		text      []string
	}
	var rows []row
	add := func(at, depth, kind int, cells ...string) {
		d := ""
		if depth > 0 {
			d = fmt.Sprint(depth)
		}
		cells[2] = h.withNote(cells[2], at) // the Detail
		rows = append(rows, row{at, depth, kind, append(cells, d, hopsText(hops, at), fmt.Sprintf("%d%%", known(w, at)))})
	}
	for _, s := range w.SectorIDs() {
		ws := w.Sectors[s].Warps
		if len(ws) == 1 {
			depth := 1
			if entry, n, ok := tunnel(w, s); ok {
				depth = n
				add(entry, n, 1, "Tunnel", fmt.Sprint(entry), fmt.Sprintf("%s to dead end %d", plural(n, "sector"), s))
			}
			add(s, depth, 0, "Dead end", fmt.Sprint(s), "")
		}
		for _, b := range ws {
			if o := w.Sectors[b]; o != nil && len(o.Warps) > 0 && !slices.Contains(o.Warps, s) {
				add(s, 0, 3, "One-way warp", fmt.Sprintf("%d → %d", s, b), fmt.Sprintf("no warp back from %d", b))
			}
		}
	}
	for _, b := range w.Bubbles() {
		if chain(w, b.Sectors) {
			continue // a tunnel: listed above
		}
		var in []string
		for _, s := range b.Sectors {
			in = append(in, fmt.Sprint(s))
		}
		add(b.Entrance, bubbleDepth(w, b), 2, "Bubble", fmt.Sprint(b.Entrance),
			fmt.Sprintf("%s behind it: %s", plural(len(b.Sectors), "sector"), strings.Join(in, " ")))
	}
	slices.SortStableFunc(rows, func(a, b row) int {
		return cmp.Or(cmp.Compare(b.depth, a.depth), cmp.Compare(hopsTo(hops, a.at), hopsTo(hops, b.at)),
			cmp.Compare(a.at, b.at), cmp.Compare(a.kind, b.kind))
	})
	r := &Report{Title: "Dead ends", Columns: []string{"Kind", "Sector", "Detail", "Depth", "Hops", "Known"}}
	for _, x := range rows {
		r.Rows = append(r.Rows, strings.Join(x.text, "\t"))
	}
	return r
}

// chain says whether sectors form a line: none has more than two
// neighbours among the known warps (a tunnel, not a bubble).
func chain(w *world.World, sectors []int) bool {
	for _, s := range sectors {
		if len(w.Neighbours(s)) > 2 {
			return false
		}
	}
	return true
}

// bubbleDepth is the most warps from a bubble's entrance to any of its
// sectors.
func bubbleDepth(w *world.World, b world.Bubble) int {
	depth := map[int]int{b.Entrance: 0}
	queue := []int{b.Entrance}
	most := 0
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		for _, n := range w.Neighbours(c) {
			if _, ok := depth[n]; ok || !slices.Contains(b.Sectors, n) {
				continue
			}
			depth[n] = depth[c] + 1
			most = max(most, depth[n])
			queue = append(queue, n)
		}
	}
	return most
}

// tunnel follows a dead end's chain of two-warp sectors back to where
// it meets the rest of the map: its entry and the sectors in it, the
// dead end included. ok is false when there is no chain, or it closes
// off at both ends (a line on its own has no entry).
func tunnel(w *world.World, dead int) (entry, n int, ok bool) {
	chain := map[int]bool{dead: true}
	prev, cur := dead, w.Sectors[dead].Warps[0]
	for {
		sec := w.Sectors[cur]
		if sec == nil || len(sec.Warps) != 2 || chain[cur] {
			break
		}
		chain[cur] = true
		next := sec.Warps[0]
		if next == prev {
			next = sec.Warps[1]
		}
		prev, cur = cur, next
	}
	if len(chain) < 2 {
		return 0, 0, false
	}
	if sec := w.Sectors[cur]; sec != nil && len(sec.Warps) == 1 {
		return 0, 0, false
	}
	return cur, len(chain), true
}

// known is the share, in percent, of the sectors within two warps of s
// that the player has seen up close: one unseen may hide a warp in.
func known(w *world.World, s int) int {
	depth := map[int]int{s: 0}
	queue := []int{s}
	seen, around := 0, 0
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if depth[c] > 0 {
			around++
			if w.Seen(c) {
				seen++
			}
		}
		if depth[c] == 2 {
			continue
		}
		for _, n := range w.Neighbours(c) {
			if _, ok := depth[n]; !ok {
				depth[n] = depth[c] + 1
				queue = append(queue, n)
			}
		}
	}
	if around == 0 {
		return 100
	}
	return seen * 100 / around
}

// ssmPairs lists the sell-steal-move pairs the known map shows: two
// ports a warp apart both ways that both buy equipment, so a sale and a
// steal at one and a warp to the other cost a turn each. A pair that
// busted the player (and when) or lies in FedSpace says so rather than
// being left out: facts, not a pick. Forget hazard clears a bust.
func (h *helper) ssmPairs() *Report {
	w := h.w
	hops := h.hopsFrom(w.Here)
	eq := groupIndex("equipment")
	buys := func(s int) *world.PortInfo {
		if p := w.Ports[s]; p != nil && len(p.Trade) == 3 && p.Trade[eq] == 'B' {
			return p
		}
		return nil
	}
	type pair struct {
		a, b *world.PortInfo
		near int
	}
	var pairs []pair
	for _, s := range w.SectorIDs() {
		a := buys(s)
		if a == nil {
			continue
		}
		for _, t := range w.Sectors[s].Warps {
			b := buys(t)
			if b == nil || t <= s || w.Sectors[t] == nil || !slices.Contains(w.Sectors[t].Warps, s) {
				continue
			}
			pairs = append(pairs, pair{a, b, min(hopsTo(hops, s), hopsTo(hops, t))})
		}
	}
	slices.SortStableFunc(pairs, func(x, y pair) int {
		return cmp.Or(cmp.Compare(x.near, y.near), cmp.Compare(x.a.Sector, y.a.Sector))
	})
	r := &Report{Title: "SSM pairs", Columns: []string{"Pair", "Ports", "Equipment", "Note", "Hops"}}
	stock := func(p *world.PortInfo) string {
		for _, rp := range p.Report {
			if rp.Product == "equipment" {
				return fmt.Sprintf("%d%%", rp.Percent)
			}
		}
		return "?"
	}
	for _, p := range pairs {
		var notes []string
		for _, x := range []*world.PortInfo{p.a, p.b} {
			if w.Busted[x.Sector] {
				note := fmt.Sprintf("busted at %d", x.Sector)
				if on := w.BustedOn[x.Sector]; on != "" {
					note += " " + on
				}
				notes = append(notes, note)
			}
			if h.fedSpace(x.Sector) {
				notes = append(notes, fmt.Sprintf("%d in FedSpace", x.Sector))
			}
			if n := h.sectorNote(x.Sector); n != "" {
				notes = append(notes, fmt.Sprintf("%d: %s", x.Sector, n))
			}
		}
		near := "?"
		if p.near != unreachable {
			near = fmt.Sprint(p.near)
		}
		r.Rows = append(r.Rows, strings.Join([]string{
			fmt.Sprintf("%d ⇄ %d", p.a.Sector, p.b.Sector),
			p.a.Name + " / " + p.b.Name,
			stock(p.a) + " / " + stock(p.b),
			strings.Join(notes, ", "), near}, "\t"))
	}
	return r
}
