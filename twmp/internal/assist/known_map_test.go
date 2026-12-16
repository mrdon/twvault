package assist

import (
	"slices"
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// The game's warp map spans sectors the player never saw: routes and
// known_map cross them, but they stay unexplored, so exploring still
// heads for the nearest of them.
func TestKnownMap(t *testing.T) {
	h := &helper{w: plainWorld()}
	h.w.Apply(events.TypeSector, []byte(`{"v":1,"type":"sector","seq":5,"source":"text","sector":1,"cluster":"The Federation","warps":[2,3]}`))
	h.w.SetMap(&events.WarpMap{Warps: [][]int{{2, 3}, {1, 4}, {1}, {2, 5}, {4}, {}}})
	var got []int
	var seen []int
	for _, k := range h.knownMap(1, -1) {
		got = append(got, k.sector)
		if k.seen {
			seen = append(seen, k.sector)
		}
	}
	if !slices.Equal(got, []int{1, 2, 3, 4, 5}) || !slices.Equal(seen, []int{1}) {
		t.Errorf("known map %v, seen %v", got, seen)
	}
	near := h.knownMap(1, 1)
	if len(near) != 3 || *near[2].hops != 1 || !slices.Equal(near[1].warps, []int{1, 4}) {
		t.Errorf("within 1 hop: %+v", near)
	}
	if r := h.route(1, 5); !slices.Equal(r, []int{1, 2, 4, 5}) {
		t.Errorf("route over the map: %v", r)
	}
	if p := h.unexplored(); !slices.Equal(p, []int{2}) {
		t.Errorf("nearest unexplored: %v", p)
	}
	kw := h.knownWarps(0, 2)
	if kw.Near != 1 || len(kw.Sectors) != 4 || kw.Sectors[3].Sector != 4 || kw.Sectors[3].Hops != 2 {
		t.Errorf("known warps: %+v", kw)
	}
	// CIM's warps don't move the ship or mark the sector seen.
	h.w.Apply(events.TypeSector, []byte(`{"v":1,"type":"sector","seq":9,"source":"cim","sector":4,"warps":[2,5]}`))
	if h.w.Here != 1 || h.w.Seen(4) {
		t.Errorf("warps only: here %d, seen %v", h.w.Here, h.w.Seen(4))
	}
}
