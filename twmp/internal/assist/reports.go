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
		Rows: []string{fmt.Sprintf("Path to %d: %s (%s)", to, strings.Join(s, " > "), plural(len(r)-1, "hop"))}}
}

// plot asks the game's course plotter for a route.
type plot struct {
	running
	to int
}

func (e *plot) label() string  { return fmt.Sprintf("Plotting a course to %d", e.to) }
func (*plot) progress() string { return "" }

func (e *plot) next(h *helper, d *events.Done) (step, end) {
	switch {
	case d == nil:
		return step{"plot", map[string]any{"to": e.to}}, end{}
	case d.OK && len(d.Path) > 1:
		h.report = pathReport(e.to, d.Path)
		return step{}, end{kind: NoteDone}
	}
	return step{}, fail(fmt.Sprintf("No route to %d known, and the computer found none.", e.to))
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
	r := &Report{Title: "Ports you know",
		Columns: []string{"Sector", "Port", "Class", "Trades", "Fuel Ore", "Organics", "Equipment", "Seen", "Hops"}}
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
		cells = append(cells, seen, hopsText(hops, p.Sector))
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
// tunnels leading to them, and one-way warps.
func (h *helper) deadEnds() *Report {
	w := h.w
	hops := h.hopsFrom(w.Here)
	type row struct {
		at   int
		kind int // order of kinds at the same hops
		text []string
	}
	var rows []row
	add := func(at, kind int, cells ...string) {
		rows = append(rows, row{at, kind, append(cells, hopsText(hops, at), fmt.Sprintf("%d%%", known(w, at)))})
	}
	for _, s := range w.SectorIDs() {
		ws := w.Sectors[s].Warps
		if len(ws) == 1 {
			add(s, 0, "Dead end", fmt.Sprint(s), "")
			if entry, n, ok := tunnel(w, s); ok {
				add(entry, 1, "Tunnel", fmt.Sprint(entry), fmt.Sprintf("%s to dead end %d", plural(n, "sector"), s))
			}
		}
		for _, b := range ws {
			if o := w.Sectors[b]; o != nil && len(o.Warps) > 0 && !slices.Contains(o.Warps, s) {
				add(s, 2, "One-way warp", fmt.Sprintf("%d → %d", s, b), fmt.Sprintf("no warp back from %d", b))
			}
		}
	}
	slices.SortStableFunc(rows, func(a, b row) int {
		return cmp.Or(cmp.Compare(hopsTo(hops, a.at), hopsTo(hops, b.at)), cmp.Compare(a.at, b.at), cmp.Compare(a.kind, b.kind))
	})
	r := &Report{Title: "Dead ends and tunnels", Columns: []string{"Kind", "Sector", "Detail", "Hops", "Known"}}
	for _, x := range rows {
		r.Rows = append(r.Rows, strings.Join(x.text, "\t"))
	}
	return r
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
