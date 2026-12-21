package assist

import (
	"cmp"
	"slices"

	"github.com/canonical/starlark/starlark"
)

// Hiding places for scripts: dead ends and bubbles the player knows,
// as the Dead ends report finds them, each with the sector to go to
// (the deepest one in it) and nearest first. A pocket the helper
// wouldn't fly into is left out, and a suspect sector (a density nobody
// explains: likely someone's ship) is never the one to go to: another
// sector of its bubble is, or the pocket is left out. So a search for
// "a dead end to make a planet in" picks one it can go to, and asked
// again after a scan, the next one (Bridge, 2026-12-21: a script picked
// a dead end, then refused to fly into it once its density was odd).

// pocket is one dead end or bubble.
type pocket struct {
	kind     string // "dead_end" or "bubble"
	sector   int    // the sector to go to
	entrance int    // the sector outside it with the way in
	sectors  []int
	hops     int
}

// pockets are the dead ends and bubbles a script may go to, nearest
// first, then deepest.
func (h *helper) pockets() []pocket {
	w := h.w
	hops := h.hopsFrom(w.Here)
	ok := func(s int) bool {
		_, reach := hops[s]
		return reach && !h.unsafe(s) && !w.FedSpace(s)
	}
	var out []pocket
	for _, s := range w.SectorIDs() {
		// A dead end: one warp out, and no known warp in from anywhere
		// else (a one-way warp in is a second way in).
		if ws := w.Sectors[s].Warps; len(ws) == 1 && ok(s) && slices.Equal(w.Neighbours(s), ws) {
			out = append(out, pocket{kind: "dead_end", sector: s, entrance: ws[0], sectors: []int{s}, hops: hops[s]})
		}
	}
	for _, b := range w.Bubbles() {
		if slices.ContainsFunc(b.Sectors, func(s int) bool { return h.hazard(s) || w.Unsafe(s) }) {
			continue
		}
		depth := map[int]int{b.Entrance: 0}
		queue := []int{b.Entrance}
		best := 0
		for len(queue) > 0 {
			c := queue[0]
			queue = queue[1:]
			for _, n := range w.Neighbours(c) {
				if _, seen := depth[n]; seen || !slices.Contains(b.Sectors, n) {
					continue
				}
				depth[n] = depth[c] + 1
				queue = append(queue, n)
				if ok(n) && (best == 0 || depth[n] > depth[best]) {
					best = n
				}
			}
		}
		if best != 0 && !(len(b.Sectors) == 1 && slices.ContainsFunc(out, func(p pocket) bool { return p.sector == best })) {
			out = append(out, pocket{kind: "bubble", sector: best, entrance: b.Entrance, sectors: slices.Clone(b.Sectors), hops: hops[best]})
		}
	}
	slices.SortStableFunc(out, func(a, b pocket) int {
		return cmp.Or(cmp.Compare(a.hops, b.hops), cmp.Compare(len(b.sectors), len(a.sectors)), cmp.Compare(a.sector, b.sector))
	})
	return out
}

func init() {
	queries["dead_ends"] = query(pocketsQuery("dead_ends"))
	queries["bubbles"] = query(pocketsQuery("bubbles"))
	builtinParams["dead_ends"] = nil
	builtinParams["bubbles"] = nil
}

// pocketsQuery is dead_ends() and bubbles(): bubbles() keeps the
// bubbles only.
func pocketsQuery(name string) func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	return func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
		if err := starlark.UnpackArgs(name, args, kw); err != nil {
			return nil, err
		}
		var out []starlark.Value
		for _, p := range h.pockets() {
			if name == "bubbles" && p.kind != "bubble" {
				continue
			}
			out = append(out, record(map[string]starlark.Value{"kind": starlark.String(p.kind), "sector": starlark.MakeInt(p.sector),
				"entrance": starlark.MakeInt(p.entrance), "sectors": ints(p.sectors), "size": starlark.MakeInt(len(p.sectors)),
				"hops": starlark.MakeInt(p.hops)}))
		}
		return starlark.NewList(out), nil
	}
}
