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
// attacked there, so a hunter has nothing to find. Nor is a sector
// displayed this call: calls take turns, so no other trader has moved
// since. A sector never seen is worth four of one seen on an earlier
// day: at one to one, long courses through known space outweighed
// short ones into the unknown, and a real call's six sweeps from the
// StarDock re-sent nearly the same 25 courses each time, the last
// three finding 9, 1 and 0 sectors never seen (TestProbeSweepGoesElsewhere).
var probeWeights = map[string]float64{
	"sector":     1, // any sector
	"unexplored": 3, // more for one never displayed nor scanned
	"dead_end":   1, // more for one with a single warp out: where traders hide
	"port":       0, // more for a known port
	"sighting":   2, // more where another trader was last seen
	"fedspace":   0, // FedSpace and the StarDock instead of the above
	"shown":      0, // one displayed this call instead of the above
	"stale":      1, // more per day since a seen dead end was displayed, up to staleDays
}

// staleDays caps the "stale" weight's days. Only dead ends age: a
// probe's course can only end at one, so nearly every probe ends at a
// dead end anyway and the weights choose which; traders park in them.
// Aging passages too would pull courses back through known space,
// which the unexplored weight keeps them out of. Three days old, a
// seen dead end is worth what a never-seen one is (5); seen yesterday,
// 3; earlier today, 2.
const staleDays = 3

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
			case h.views[s] != nil: // displayed this call (script_fight.go)
				return weights["shown"]
			case w.FedSpace(s) || s == dock:
				return weights["fedspace"]
			}
			v := weights["sector"]
			if !w.Seen(s) && w.Scanned[s] == nil {
				v += weights["unexplored"]
			}
			if len(w.Map[s]) == 1 {
				v += weights["dead_end"]
				if age, ok := h.shownAge(s); ok { // never seen: "unexplored" instead
					v += weights["stale"] * float64(min(age, staleDays))
				}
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
				return nil, fmt.Errorf("probe_plan: no weight %q (sector, unexplored, dead_end, port, sighting, fedspace, shown, stale)", k)
			}
			f, ok := starlark.AsFloat(kv[1])
			if !ok {
				return nil, fmt.Errorf("probe_plan: weight %s must be a number", k)
			}
			weights[k] = f
		}
	}
	if launches != starlark.None {
		hops, err := starlark.AsInt32(launches)
		if err != nil || hops < 0 {
			return nil, fmt.Errorf("probe_plan: launches must be a number of hops, 0 or more")
		}
		return probeValue(h.planProbes(n, from, skip, weights, hops)), nil
	}
	return probeValue(h.planProbes(n, from, skip, weights, -1)), nil
}

// KnownProbePlan is probe_plan's answer: where to send n ether probes
// from Near, best first, and with Launches asked for, the launch
// sectors nearby ranked. Fog of war as probe_plan: the game's warp map
// and the player's own notebook only.
type KnownProbePlan struct {
	Near    int           `json:"near"`
	Value   float64       `json:"value"`
	Sectors int           `json:"sectors"`
	Exact   bool          `json:"exact"`
	Targets []ProbeTarget `json:"targets"`
	// TargetsMore counts targets cut to fit (the Ask tools' cap).
	TargetsMore  int           `json:"targets_more,omitempty"`
	Launches     []ProbeLaunch `json:"launches,omitempty"`
	LaunchesMore int           `json:"launches_more,omitempty"`
}

// ProbeTarget is one probe of a plan (probeplan.Target).
type ProbeTarget struct {
	Sector int     `json:"sector"`
	Path   []int   `json:"path"`
	Shows  []int   `json:"shows"`
	New    []int   `json:"new"`
	Gain   float64 `json:"gain"`
}

// ProbeLaunch is a launch sector ranked by what the probes would show
// from it.
type ProbeLaunch struct {
	Sector  int     `json:"sector"`
	Hops    int     `json:"hops"`
	Value   float64 `json:"value"`
	Sectors int     `json:"sectors"`
}

// planProbes plans n probes from a sector; launches is the hops to rank
// launch sectors within, -1 for none. Script and Ask share it.
func (h *helper) planProbes(n, from int, skip map[int]bool, weights map[string]float64, launches int) KnownProbePlan {
	g, exact := h.probeGraph()
	o := h.probeSight(weights, skip)
	p := probeplan.Make(g, from, n, o)
	out := KnownProbePlan{Near: from, Value: p.Value, Sectors: p.Sectors, Exact: exact, Targets: []ProbeTarget{}}
	for _, t := range p.Targets {
		out.Targets = append(out.Targets, ProbeTarget{Sector: t.Sector, Path: t.Path, Shows: t.Shows, New: t.New, Gain: t.Gain})
	}
	if launches >= 0 {
		out.Launches = h.probeLaunches(g, from, launches, n, o)
	}
	return out
}

// probeValue is a plan as a script sees it.
func probeValue(p KnownProbePlan) starlark.Value {
	var ts []starlark.Value
	for _, t := range p.Targets {
		ts = append(ts, record(map[string]starlark.Value{
			"sector": starlark.MakeInt(t.Sector), "path": ints(t.Path), "shows": ints(t.Shows),
			"new": ints(t.New), "gain": starlark.Float(t.Gain),
		}))
	}
	out := map[string]starlark.Value{
		"near": starlark.MakeInt(p.Near), "value": starlark.Float(p.Value),
		"sectors": starlark.MakeInt(p.Sectors), "exact": starlark.Bool(p.Exact),
		"targets": starlark.NewList(ts), "launches": starlark.None,
	}
	if p.Launches != nil {
		var ls []starlark.Value
		for _, l := range p.Launches {
			ls = append(ls, record(map[string]starlark.Value{
				"sector": starlark.MakeInt(l.Sector), "hops": starlark.MakeInt(l.Hops),
				"value": starlark.Float(l.Value), "sectors": starlark.MakeInt(l.Sectors),
			}))
		}
		out["launches"] = starlark.NewList(ls)
	}
	return record(out)
}

// probeLaunches ranks the sectors within hops of near (over known
// warps around hazards, as a move would go) by what n probes launched
// there would show.
func (h *helper) probeLaunches(g probeplan.Graph, near, hops, n int, o probeplan.Sight) []ProbeLaunch {
	reach := h.hopsFrom(near)
	var cands []int
	for s, d := range reach {
		if d <= hops {
			cands = append(cands, s)
		}
	}
	slices.SortFunc(cands, func(a, b int) int { return cmp.Or(cmp.Compare(reach[a], reach[b]), cmp.Compare(a, b)) })
	cands = cands[:min(len(cands), maxLaunches)]
	out := []ProbeLaunch{}
	for _, l := range probeplan.Rank(g, cands, n, o) {
		out = append(out, ProbeLaunch{Sector: l.Sector, Hops: reach[l.Sector], Value: l.Value, Sectors: l.Sectors})
	}
	return out
}
