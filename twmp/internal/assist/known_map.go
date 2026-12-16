package assist

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/canonical/starlark/starlark"

	"github.com/mrdon/twvault/internal/events"
)

// The player's known map: every sector whose warps they know, from the
// game's warp map (docs/events.md warp_map: the whole universe's warps,
// which any player can map with the course plotter for no turns), the
// sectors displayed to them, and the courses they were shown. Warps
// only: a sector known from the map alone is still unexplored (seen
// False), its port and the rest unknown, as sector(n) has it.

// askMap asks the game for its warp map when the helper doesn't have it
// by a turn's end: the game sends it with the session's first turn, so
// a helper that came in later (attached mid-session, restarted) missed
// it. Once a session, whatever the answer: a game without the warp_map
// action answers with an error, and asking again would get the same.
// It types nothing into the game and shows the player nothing.
func (h *helper) askMap() {
	if h.mapAsked || !h.start || len(h.w.Map) > 0 {
		return
	}
	h.mapAsked = true
	h.sendJSON(map[string]any{"type": events.TypeDo, "id": "warp_map", "action": events.TypeWarpMap})
}

// knownSector is one sector of the known map. Hops is nil when no known
// route reaches it from where the map was asked about.
type knownSector struct {
	sector int
	warps  []int
	seen   bool
	hops   *int
}

// knownMap is the known sectors within maxHops of near (any distance
// when maxHops < 0, unreachable ones too), nearest first, then by
// number. Hops are over known warps around hazards, as routes go.
func (h *helper) knownMap(near, maxHops int) []knownSector {
	w := h.w
	var hops map[int]int
	if near > 0 {
		hops = h.hopsFrom(near)
	}
	ids := map[int]bool{}
	for s := range w.Map {
		ids[s] = true
	}
	for s, sec := range w.Sectors {
		if len(sec.Warps) > 0 {
			ids[s] = true
		}
	}
	for s := range w.Links {
		ids[s] = true
	}
	var out []knownSector
	for s := range ids {
		k := knownSector{sector: s, warps: warpsOf(w, s), seen: w.Seen(s)}
		if n, ok := hops[s]; ok {
			k.hops = &n
		}
		if maxHops >= 0 && (k.hops == nil || *k.hops > maxHops) {
			continue
		}
		out = append(out, k)
	}
	slices.SortFunc(out, func(a, b knownSector) int {
		ha, hb := unreachable, unreachable
		if a.hops != nil {
			ha = *a.hops
		}
		if b.hops != nil {
			hb = *b.hops
		}
		return cmp.Or(cmp.Compare(ha, hb), cmp.Compare(a.sector, b.sector))
	})
	return out
}

func init() {
	queries["known_map"] = query(func(h *helper, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
		var near, maxHops starlark.Value = starlark.None, starlark.None
		if err := starlark.UnpackArgs("known_map", args, kw, "near?", &near, "max_hops?", &maxHops); err != nil {
			return nil, err
		}
		from, limit := h.w.Here, -1
		if near != starlark.None {
			n, err := starlark.AsInt32(near)
			if err != nil {
				return nil, err
			}
			from = n
		}
		if maxHops != starlark.None {
			n, err := starlark.AsInt32(maxHops)
			if err != nil || n < 0 {
				return nil, fmt.Errorf("known_map: max_hops must be a whole number, 0 or more")
			}
			limit = n
		}
		var out []starlark.Value
		for _, k := range h.knownMap(from, limit) {
			var hv starlark.Value = starlark.None
			if k.hops != nil {
				hv = starlark.MakeInt(*k.hops)
			}
			out = append(out, record(map[string]starlark.Value{"number": starlark.MakeInt(k.sector),
				"warps": ints(k.warps), "seen": starlark.Bool(k.seen), "hops": hv}))
		}
		return starlark.NewList(out), nil
	})
}

// KnownWarps is the known map near a sector, for the model: each
// sector's warps, hops from Near, and whether it was ever displayed up
// close (seen). Unseen sectors' warps come from the game's warp map or
// a course: nothing else of them is known.
type KnownWarps struct {
	Near    int              `json:"near"`
	Sectors []KnownMapSector `json:"sectors"`
	More    int              `json:"more,omitempty"`
}

// KnownMapSector is one sector of KnownWarps.
type KnownMapSector struct {
	Sector int   `json:"sector"`
	Hops   int   `json:"hops"`
	Warps  []int `json:"warps"`
	Seen   bool  `json:"seen,omitempty"`
}

func (v traderView) KnownWarps(ctx context.Context, sector, maxHops int) (KnownWarps, error) {
	return onHelper(ctx, v.h, func(h *helper) KnownWarps { return h.knownWarps(sector, maxHops) })
}

func (h *helper) knownWarps(sector, maxHops int) KnownWarps {
	near, maxHops := h.around(sector, maxHops)
	out := KnownWarps{Near: near, Sectors: []KnownMapSector{}}
	if near <= 0 {
		return out
	}
	for _, k := range h.knownMap(near, maxHops) {
		out.Sectors = append(out.Sectors, KnownMapSector{Sector: k.sector, Hops: *k.hops, Warps: k.warps, Seen: k.seen})
	}
	return out
}
