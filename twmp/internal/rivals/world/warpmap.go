package world

import "github.com/mrdon/twvault/internal/events"

// SetMap keeps the game's warp map (docs/events.md warp_map): every
// sector's warps, which a player can map for no turns with the course
// plotter. Only a player's helper calls it; a sector in it is still
// unexplored (Seen) until displayed.
func (w *World) SetMap(m *events.WarpMap) {
	w.Map = make(map[int][]int, len(m.Warps))
	for i, ws := range m.Warps {
		if len(ws) > 0 {
			w.Map[i+1] = ws
		}
	}
}

// warpsOnly keeps a sector's warps from CIM's warp dump, a line for
// each sector the player explored: the ship is not there and nothing
// else of the sector was shown, so it moves nothing and marks nothing
// seen. (The computer's I for one sector still goes through sector:
// fakes and tests send displays without a cluster too, so a missing
// cluster can't tell them apart.)
func (w *World) warpsOnly(s int, warps []int) {
	if len(warps) == 0 {
		return
	}
	if sec := w.Sectors[s]; sec != nil {
		sec.Warps = warps
		return
	}
	if w.Links == nil {
		w.Links = map[int][]int{}
	}
	w.Links[s] = warps
}
