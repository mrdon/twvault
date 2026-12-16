package assist

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/canonical/starlark/starlark"

	"github.com/mrdon/twvault/twmp/internal/assist/probeplan"
)

// probe_plan: where to send ether probes so that a few of them show as
// many sectors worth looking at as possible (probeplan has the method).
// A query: it reads the notebook and sends the game nothing.
//
// Fog of war: the graph is the game's warp map (warps only, which any
// player can plot), else the warps the player has seen; what a sector
// is worth and where a probe would die come from the player's own
// notebook.

// probeWeights are what seeing a sector is worth, by what the notebook
// knows of it; a script's weights dict overrides any of them. FedSpace
// and the StarDock are worth nothing by default: no one can be
// attacked there, so a hunter has nothing to find.
var probeWeights = map[string]float64{
	"sector":     1, // any sector
	"unexplored": 1, // more for one never displayed nor scanned
	"dead_end":   1, // more for one with a single warp out: where traders hide
	"port":       0, // more for a known port
	"sighting":   2, // more where another trader was last seen
	"fedspace":   0, // FedSpace and the StarDock instead of the above
}

// maxLaunches caps the launch sectors probe_plan weighs, nearest first,
// so a script can't spend the helper's time on the whole universe.
const maxLaunches = 60

// probeGraph is the game's warps when the helper has its map (exact:
// the game's own courses), else the warps the player knows.
func (h *helper) probeGraph() (probeplan.Graph, bool) {
	w := h.w
	exact := len(w.Map) > 0
	n := max(w.MaxSector(), h.nb.Sectors)
	for s := range w.Map {
		n = max(n, s)
	}
	g := probeplan.Graph{Warps: make([][]int, n+1), Avoid: func(s int) bool { return w.Avoids[s] }}
	for s := 1; s <= n; s++ {
		if exact {
			g.Warps[s] = w.Map[s]
		} else {
			g.Warps[s] = w.Warps(s)
		}
	}
	return g, exact
}

// probeSight is what the notebook says of each sector for a probe.
func (h *helper) probeSight(weights map[string]float64, skip map[int]bool) probeplan.Sight {
	w := h.w
	sighted := map[int]bool{}
	for _, s := range w.Others {
		sighted[s.Sector] = true
	}
	dock := w.StarDock()
	return probeplan.Sight{
		Weight: func(s int) float64 {
			switch {
			case skip[s]:
				return 0
			case w.FedSpace(s) || s == dock:
				return weights["fedspace"]
			}
			v := weights["sector"]
			if !w.Seen(s) && w.Scanned[s] == nil {
				v += weights["unexplored"]
			}
			if len(w.Map[s]) == 1 {
				v += weights["dead_end"]
			}
			if w.Ports[s] != nil {
				v += weights["port"]
			}
			if sighted[s] {
				v += weights["sighting"]
			}
			return v
		},
		Stops: w.ProbeStops,
		Fighters: func(s int) bool {
			if f := h.nb.Fighters; f != nil && f.Sectors[s].Count > 0 {
				return true
			}
			sec := w.Sectors[s]
			return sec != nil && sec.Fighters != nil && sec.Fighters.Count > 0
		},
	}
}

func init() {
	builtinParams["probe_plan"] = []string{"n", "near?", "skip?", "weights?", "launches?"}
	queries["probe_plan"] = query(probePlanQuery)
}

func probePlanQuery(h *helper, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	var n int
	var near, launches starlark.Value = starlark.None, starlark.None
	var skipV *starlark.List
	var weightsV *starlark.Dict
	if err := starlark.UnpackArgs("probe_plan", args, kw, "n", &n, "near?", &near, "skip?", &skipV,
		"weights?", &weightsV, "launches?", &launches); err != nil {
		return nil, err
	}
	if n < 1 || n > 25 {
		return nil, fmt.Errorf("probe_plan: n must be 1 to 25 (a ship carries at most 25 probes)")
	}
	from := h.w.Here
	if near != starlark.None {
		v, err := starlark.AsInt32(near)
		if err != nil {
			return nil, fmt.Errorf("probe_plan: near must be a sector number")
		}
		from = v
	}
	skip := map[int]bool{}
	if skipV != nil {
		for i := range skipV.Len() {
			v, err := starlark.AsInt32(skipV.Index(i))
			if err != nil {
				return nil, fmt.Errorf("probe_plan: skip must be a list of sector numbers")
			}
			skip[v] = true
		}
	}
	weights := maps.Clone(probeWeights)
	if weightsV != nil {
		for _, kv := range weightsV.Items() {
			k, _ := starlark.AsString(kv[0])
			if _, ok := probeWeights[k]; !ok {
				return nil, fmt.Errorf("probe_plan: no weight %q (sector, unexplored, dead_end, port, sighting, fedspace)", k)
			}
			f, ok := starlark.AsFloat(kv[1])
			if !ok {
				return nil, fmt.Errorf("probe_plan: weight %s must be a number", k)
			}
			weights[k] = f
		}
	}
	g, exact := h.probeGraph()
	o := h.probeSight(weights, skip)
	p := probeplan.Make(g, from, n, o)
	out := map[string]starlark.Value{
		"near": starlark.MakeInt(from), "value": starlark.Float(p.Value),
		"sectors": starlark.MakeInt(p.Sectors), "exact": starlark.Bool(exact),
		"targets": probeTargets(p), "launches": starlark.None,
	}
	if launches != starlark.None {
		hops, err := starlark.AsInt32(launches)
		if err != nil || hops < 0 {
			return nil, fmt.Errorf("probe_plan: launches must be a number of hops, 0 or more")
		}
		out["launches"] = h.probeLaunches(g, from, hops, n, o)
	}
	return record(out), nil
}

func probeTargets(p probeplan.Plan) *starlark.List {
	var ts []starlark.Value
	for _, t := range p.Targets {
		ts = append(ts, record(map[string]starlark.Value{
			"sector": starlark.MakeInt(t.Sector), "path": ints(t.Path), "shows": ints(t.Shows),
			"new": ints(t.New), "gain": starlark.Float(t.Gain),
		}))
	}
	return starlark.NewList(ts)
}

// probeLaunches ranks the sectors within hops of near (over known
// warps around hazards, as a move would go) by what n probes launched
// there would show.
func (h *helper) probeLaunches(g probeplan.Graph, near, hops, n int, o probeplan.Sight) *starlark.List {
	reach := h.hopsFrom(near)
	var cands []int
	for s, d := range reach {
		if d <= hops {
			cands = append(cands, s)
		}
	}
	slices.SortFunc(cands, func(a, b int) int { return cmp.Or(cmp.Compare(reach[a], reach[b]), cmp.Compare(a, b)) })
	cands = cands[:min(len(cands), maxLaunches)]
	var out []starlark.Value
	for _, l := range probeplan.Rank(g, cands, n, o) {
		out = append(out, record(map[string]starlark.Value{
			"sector": starlark.MakeInt(l.Sector), "hops": starlark.MakeInt(reach[l.Sector]),
			"value": starlark.Float(l.Value), "sectors": starlark.MakeInt(l.Sectors),
		}))
	}
	return starlark.NewList(out)
}
