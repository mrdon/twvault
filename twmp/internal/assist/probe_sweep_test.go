package assist_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/assist/textui"
)

// branches is two arms out of 11: 11-12-13-14 and 11-20-21-22-23, the
// longer arm first in the plan. Sector numbers past 23 don't exist.
func branches(g *fakeGame) {
	g.here = 11
	g.warps = map[int][]int{11: {12, 20}, 12: {11, 13}, 13: {12, 14}, 14: {13},
		20: {11, 21}, 21: {20, 22}, 22: {21, 23}, 23: {22}}
	g.warpMap = make([][]int, 23)
	for s, ws := range g.warps {
		g.warpMap[s-1] = ws
	}
}

func sweepItem(t *testing.T, v assist.View) assist.Item {
	t.Helper()
	for _, sec := range v.Sections {
		for _, it := range sec.Items {
			if it.ID == "probesweep" {
				if it.Key != "" {
					t.Errorf("new items get no key: %q", it.Key)
				}
				return it
			}
		}
	}
	t.Fatal("no Probe sweep offered")
	return assist.Item{}
}

// Probe sweep sends each probe down the arm that shows the most it
// hasn't seen, and stops at the first trader a probe shows.
func TestProbeSweep(t *testing.T) {
	c := play(t, &memStore{}, branches, func(g *fakeGame) { g.probes = 3 })
	if _, ok := textui.Pick(c.ready(t), "E"); !ok {
		t.Fatal("no Probe item")
	}
	sweepItem(t, c.ready(t))
	v := c.runID(t, "probesweep", "3", "yes", "no", "no", "0")
	if v.Note != "Sent 2 probes, saw 7 sectors. Nothing left worth a probe from here." {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `probe {"sector":23}`, `probe {"sector":14}`)

	c = play(t, &memStore{}, branches, func(g *fakeGame) {
		g.probes = 3
		g.shown = map[int]map[string]any{22: {"traders": []map[string]any{{"name": "Zed", "ship_type": "Scout Marauder"}}}}
	})
	v = c.runID(t, "probesweep", "3", "yes", "no", "no", "0")
	if v.Note != "Spotted Zed (22). Sent 1 probe, saw 4 sectors." {
		t.Fatalf("note %q", v.Note)
	}
}

// Told to, the sweep stops at the first probe destroyed: someone's
// fighters are there. Not told to, it sends the rest.
func TestProbeSweepStopsAtLoss(t *testing.T) {
	dies := func(g *fakeGame) { g.probes = 3; g.probeDies = map[int]bool{21: true} }
	c := play(t, &memStore{}, branches, dies)
	v := c.runID(t, "probesweep", "3", "yes", "yes", "no", "0")
	if !strings.HasPrefix(v.Note, "Probe destroyed entering 21. Sent 1 probe") {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `probe {"sector":23}`)

	c = play(t, &memStore{}, branches, dies)
	v = c.runID(t, "probesweep", "3", "yes", "no", "no", "0")
	if strings.HasPrefix(v.Note, "Probe destroyed") {
		t.Fatalf("stopped though not told to: %q", v.Note)
	}
}

// Without probes aboard, and no StarDock known to buy them at, there is
// nothing to sweep with.
func TestProbeSweepNeedsProbes(t *testing.T) {
	c := play(t, &memStore{}, branches)
	for _, sec := range c.ready(t).Sections {
		for _, it := range sec.Items {
			if it.ID == "probesweep" {
				t.Fatal("offered with no probes aboard")
			}
		}
	}
}

// Out of probes, the sweep restocks at the StarDock with what the
// credits above "Keep credits" buy, comes back and carries on.
func TestProbeSweepRestocks(t *testing.T) {
	var bought []any
	c := play(t, &memStore{}, branches, func(g *fakeGame) {
		g.probes, g.dock, g.credits = 1, 20, 10000
		g.pre = func(g *fakeGame, action string, args map[string]any, done map[string]any) ([]map[string]any, bool) {
			if action != "buy" {
				return nil, false
			}
			items, _ := args["items"].(map[string]any)
			n, _ := items["ether_probes"].(float64)
			bought = append(bought, items["ether_probes"])
			g.probes += int(n)
			g.credits -= int64(n) * 3000
			done["bought"] = []map[string]any{{"item": "ether_probes", "count": int(n)}}
			return nil, true
		}
	})
	v := c.runID(t, "probesweep", "3", "no", "no", "yes", "4000")
	if v.Note != "Sent 2 probes, saw 7 sectors. Nothing left worth a probe from here." {
		t.Fatalf("note %q", v.Note)
	}
	if len(bought) != 1 || bought[0] != float64(2) {
		t.Errorf("bought %v, want 2 (6,000 credits over the 4,000 kept)", bought)
	}
	wantCommands(t, c.g, `probe {"sector":23}`, `move {"sector":20}`, `buy {"items":{"ether_probes":2}}`, `info {}`, `move {"sector":11}`, `probe {"sector":14}`)
}

// probe_plan from a script: targets best first, skip and weights, the
// launch ranking, and whether the courses are the game's own.
func TestProbePlanQuery(t *testing.T) {
	src := `meta = {"name": "P"}
def main(a):
    p = probe_plan(2)
    out = ["%s %d" % (p.exact, p.sectors)]
    for t in p.targets:
        out.append("%d:%s" % (t.sector, ",".join([str(s) for s in t.new])))
    q = probe_plan(1, skip = [21, 22, 23], weights = {"dead_end": 0}, launches = 1)
    out.append("skip %d" % q.targets[0].sector)
    out.append(" ".join(["%d/%d" % (l.sector, l.sectors) for l in q.launches]))
    return "; ".join(out)
`
	c := playWith(t, assist.Options{Scripts: scripts(src)}, branches, func(g *fakeGame) { g.probes = 3 })
	v := c.runID(t, "script:1")
	// From 20 a probe passes 11, the ship's sector: displayed this call,
	// so worth nothing, and 20 no longer beats launching here.
	want := "True 7; 23:20,21,22,23; 14:12,13,14; skip 14; 11/3 20/3 12/2"
	if v.Note != want {
		t.Fatalf("note %q, want %q", v.Note, want)
	}
	bad := "meta = {\"name\": \"P\"}\ndef main(a):\n    probe_plan(1, weights = {\"nope\": 1})\n"
	c = playWith(t, assist.Options{Scripts: scripts(bad)}, branches)
	if v := c.runID(t, "script:1"); !strings.Contains(v.Note, `no weight "nope"`) {
		t.Fatalf("bad weight: %q", v.Note)
	}
}

// Ask's probe_plan is the script's: the same plan from here with the
// default weights, launches ranked only when asked for.
func TestProbePlanView(t *testing.T) {
	a := &fakeAnswerer{}
	c := playWith(t, assist.Options{Scripts: scripts(), Answerer: a}, branches)
	v := traderView(t, c, a)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p, err := v.ProbePlan(ctx, 2, -1)
	if err != nil || p.Near != 11 || !p.Exact || p.Sectors != 7 || len(p.Targets) != 2 || p.Launches != nil ||
		p.Targets[0].Sector != 23 || !slices.Equal(p.Targets[0].Path, []int{11, 20, 21, 22, 23}) {
		t.Fatalf("plan %+v %v", p, err)
	}
	p, err = v.ProbePlan(ctx, 1, 1)
	// 12 shows no more than here does (11 itself was displayed this
	// call), so here ranks first.
	if err != nil || len(p.Launches) != 3 || p.Launches[0].Hops != 0 || p.Launches[1].Sector != 12 {
		t.Fatalf("launches %+v %v", p.Launches, err)
	}
}

// With none aboard but the StarDock known (the last sweep sent them all),
// Probe sweep is still offered, restock on: it buys first and goes on.
func TestProbeSweepRestocksFirst(t *testing.T) {
	var bought []any
	c := play(t, &memStore{}, branches, func(g *fakeGame) {
		// At the StarDock, so the helper knows where it is.
		g.probes, g.dock, g.here, g.credits, g.gear = 0, 20, 20, 10000, true
		g.pre = func(g *fakeGame, action string, args map[string]any, done map[string]any) ([]map[string]any, bool) {
			if action != "buy" {
				return nil, false
			}
			items, _ := args["items"].(map[string]any)
			n, _ := items["ether_probes"].(float64)
			bought = append(bought, items["ether_probes"])
			g.probes += int(n)
			g.credits -= int64(n) * 3000
			done["bought"] = []map[string]any{{"item": "ether_probes", "count": int(n)}}
			return nil, true
		}
	})
	it, ok := item(c.ready(t), assist.SectionCommands, "probesweep")
	if !ok {
		t.Fatal("not offered with none aboard and the StarDock known")
	}
	if it.Detail != "none aboard: restocks first" || it.Asks[3].Default != "yes" {
		t.Errorf("detail %q, restock default %q", it.Detail, it.Asks[3].Default)
	}
	v := c.runID(t, "probesweep", "2", "no", "no", "", "4000")
	if len(bought) != 1 || bought[0] != float64(2) {
		t.Errorf("bought %v, want 2 (6,000 credits over the 4,000 kept); note %q", bought, v.Note)
	}
	if !strings.HasPrefix(v.Note, "Sent 2 probes") {
		t.Errorf("note %q", v.Note)
	}
	c = play(t, &memStore{}, branches, func(g *fakeGame) { g.dock, g.here, g.gear = 20, 20, true })
	if v := c.runID(t, "probesweep", "2", "no", "no", "no", "0"); !strings.Contains(v.Note, "Restock at StarDock") {
		t.Errorf("restock declined with none aboard: %+v", v)
	}
}

// A planet a probe shows that isn't the player's is listed, and told to,
// the sweep stops at the first; Terra in Sol never counts.
func TestProbeSweepStopsAtPlanet(t *testing.T) {
	withPlanet := func(g *fakeGame) {
		g.probes = 3
		g.shown = map[int]map[string]any{22: {"planets": []map[string]any{{"name": "Ironhold"}}}}
	}
	c := play(t, &memStore{}, branches, withPlanet)
	v := c.runID(t, "probesweep", "3", "no", "no", "no", "0", "yes")
	if v.Note != "Found planet Ironhold (22). Sent 1 probe, saw 4 sectors." {
		t.Fatalf("note %q", v.Note)
	}
	c = play(t, &memStore{}, branches, withPlanet)
	v = c.runID(t, "probesweep", "3", "no", "no", "no", "0", "no")
	if !strings.HasSuffix(v.Note, "Nothing left worth a probe from here. Planets: Ironhold (22).") {
		t.Fatalf("note %q", v.Note)
	}
}
