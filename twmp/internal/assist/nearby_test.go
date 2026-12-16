package assist_test

import (
	"encoding/json"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist"
)

// nearbyMap is the ship at 20 with three warps: 21 (a port, and past
// it 30, where Bob's fighters, a trader and a planet were seen, and 31,
// a dead end never visited), 22 (one way: no warp back; past it 40)
// and 23 (a dead end back to 20). 31 holds a port and fighters the
// player was never shown.
func nearbyMap(g *fakeGame) {
	g.here = 20
	g.warps = map[int][]int{20: {21, 22, 23}, 21: {20, 30, 31}, 22: {40}, 23: {20}, 30: {21, 32}, 31: {21}, 40: {22, 41}}
	g.trade = map[int]string{21: "BSS", 31: "SSB"}
	g.shown = map[int]map[string]any{
		30: {"fighters": map[string]any{"count": 40, "owner": "Bob"}, "traders": []map[string]any{{"name": "Zed"}},
			"planets": []map[string]any{{"name": "Rest", "class": "M"}}},
		31: {"fighters": map[string]any{"count": 9, "owner": "Bob"}},
	}
	g.warpMap = make([][]int, 41)
	for s, ws := range g.warps {
		g.warpMap[s-1] = ws
	}
	for i := range g.warpMap {
		if g.warpMap[i] == nil {
			g.warpMap[i] = []int{i + 2}
		}
	}
}

func TestNearby(t *testing.T) {
	store := &memStore{b: []byte(`{"helper":{"hazards":{"22":{"why":"mines"}},"sector_notes":{"30":"Bob's base","40":"avoid: his mines","20":"home"}}}`)}
	c := play(t, store, nearbyMap)
	c.g.reveal(21, 30)
	c.quiet()
	c.g.waitAfter([]map[string]any{{"type": events.TypeScan, "kind": "density",
		"sectors": []map[string]any{{"sector": 21, "density": 100}, {"sector": 31, "density": 545}}}}, nil, nil)
	c.quiet()
	v := c.v.until(t, "the neighbourhood", func(v assist.View) bool {
		return v.Nearby != nil && len(v.Nearby.Warps) == 3 && v.Nearby.Warps[0].Density != nil && !v.Nearby.Warps[0].Density.Guess
	})
	nb := v.Nearby
	if nb.Sector != 20 || nb.Here.Sector != 20 || nb.Here.Note != "home" {
		t.Fatalf("here: %+v", nb)
	}
	w21, w22, w23 := nb.Warps[0], nb.Warps[1], nb.Warps[2]
	if w21.Sector != 21 || !w21.Explored || w21.Port == nil || w21.Port.Trade != "BSS" || w21.OneWay || w21.DeadEnd ||
		w21.Density.D != 100 {
		t.Errorf("21: %s", js(w21.NearSector))
	}
	if len(w21.Next) != 2 || w21.Next[0].Sector != 30 || w21.Next[1].Sector != 31 {
		t.Fatalf("past 21: %s", js(w21.Next))
	}
	s30, s31 := w21.Next[0], w21.Next[1]
	if !s30.Explored || s30.Fighters == nil || s30.Fighters.Count != 40 || s30.Fighters.Owner != "Bob" ||
		len(s30.Traders) != 1 || s30.Traders[0] != "Zed" || s30.Planets != 1 || s30.Note != "Bob's base" || s30.Hit != "" {
		t.Errorf("30: %s", js(s30))
	}
	// What a planet and 40 fighters weigh, with no scan of 30.
	if d := s30.Density; d == nil || !d.Guess || d.D != 500+40*5 {
		t.Errorf("30's density: %s", js(d))
	}
	// Never shown: its warps (a dead end) and the scan's reading, no
	// port, no fighters, no guess.
	if s31.Explored || s31.Port != nil || s31.Fighters != nil || s31.Planets != 0 || !s31.DeadEnd ||
		s31.Density == nil || s31.Density.D != 545 || s31.Density.Guess {
		t.Errorf("31: %s", js(s31))
	}
	if w22.Sector != 22 || !w22.OneWay || w22.Hit != "mines" || w22.Explored || len(w22.Next) != 1 || w22.Next[0].Sector != 40 {
		t.Errorf("22: %s", js(w22))
	}
	// The player's own note, and an "avoid" one a hazard as everywhere.
	if s40 := w22.Next[0]; s40.Note != "avoid: his mines" || s40.Hit == "" {
		t.Errorf("40: %s", js(s40))
	}
	if w23.Sector != 23 || !w23.DeadEnd || w23.OneWay || len(w23.Next) != 0 {
		t.Errorf("23: %s", js(w23))
	}
	// The reading outlasts the call.
	c.hangUp(t)
	var top struct {
		Helper struct {
			Densities map[string]map[string]any `json:"densities"`
		} `json:"helper"`
	}
	if err := json.Unmarshal([]byte(store.saved()), &top); err != nil || top.Helper.Densities["31"]["d"] != 545.0 {
		t.Errorf("saved densities: %v %v", top.Helper.Densities, err)
	}
}

// FedSpace and the StarDock are rules anyone knows, shown unexplored.
func TestNearbyFedSpace(t *testing.T) {
	c := play(t, &memStore{})
	v := c.v.until(t, "the neighbourhood", func(v assist.View) bool { return v.Nearby != nil })
	if !v.Nearby.Here.Fed || len(v.Nearby.Warps) != 1 || !v.Nearby.Warps[0].Fed {
		t.Errorf("Terra's neighbourhood: %s", js(v.Nearby))
	}
}

func js(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
