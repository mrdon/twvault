package tw103d

import (
	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/tw103d/twdata"
)

// The universe's warps are player knowledge: the computer's course
// plotter (and CIM's F) searches the real warp graph for any two
// sectors, for no turns, so a player can recover every warp by plotting
// courses (zero-turn mapping). Saving them that busywork, the decoder
// sends the whole map once, with the session's first turn. Only the
// warps: what else a sector record holds stays hidden.
//
// The map is read from TWDATA.DAT when the session starts, as with the
// program's constant tables (Session.Dir): 1.03d's warps never change
// once BIGBANG made them. A replay restores the game directory the
// recording started from before the session starts, so it reads the
// same map.

// readWarpMap is every sector's warps in the game in dir, nil when the
// file can't be read or holds no sectors.
func readWarpMap(dir string) *events.WarpMap {
	secs, err := twdata.Sectors.ReadAll(dir)
	if err != nil || len(secs) == 0 {
		return nil
	}
	m := &events.WarpMap{Warps: make([][]int, len(secs))}
	for i, s := range secs {
		m.Warps[i] = s.Warps()
		if m.Warps[i] == nil {
			m.Warps[i] = []int{}
		}
	}
	m.Source = events.SourceFile
	return m
}

// warpMapOnce returns the map the first time, then nothing.
func (d *Decoder) warpMapOnce() []events.Semantic {
	if d.warps == nil {
		return nil
	}
	m := d.warps
	d.warps = nil
	return []events.Semantic{m}
}

// warpMapAct is the warp_map action: the map sent again, for a client
// that missed it at the start. It types nothing, so costs no turns, and
// may run at any prompt.
type warpMapAct struct{ m *events.WarpMap }

func (*warpMapAct) Start() []string { return nil }

func (a *warpMapAct) Step(*events.Turn, []events.Semantic) events.Step {
	m := *a.m // a copy: the log fills in its own seq and header
	return events.Step{Events: []events.Semantic{&m}, Done: &events.Done{OK: true}}
}
