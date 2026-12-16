package assist_test

import (
	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist/probeplan"
)

// probe is an ether probe sent to sector: the sectors on the game's
// course, up to one that destroys it. Call with g.mu held. With a warp
// map the course is the game's plotter's (probeplan.Courses), as a real
// game's is; route's search picks differently among equal courses.
func (g *fakeGame) probe(sector int, fail func(string), done map[string]any) []map[string]any {
	path := g.route(g.here, sector)
	if g.warpMap != nil {
		ws := append([][]int{nil}, g.warpMap...)
		path = probeplan.Courses(probeplan.Graph{Warps: ws}, g.here).Path(sector)
	}
	if g.probes == 0 || path == nil {
		fail(events.ReasonRefused)
		return nil
	}
	g.probes--
	scan := map[string]any{"type": events.TypeScan, "kind": "probe"}
	var ss []map[string]any
	for _, s := range path[1:] {
		if g.probeDies[s] {
			scan["destroyed_in"] = s
			break
		}
		v := g.sector(s)
		delete(v, "type")
		delete(v, "warps")
		ss = append(ss, v)
	}
	scan["sectors"] = ss
	done["sector"] = sector
	return []map[string]any{scan}
}
