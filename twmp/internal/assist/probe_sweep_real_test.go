package assist_test

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist/probeplan"
)

// Probe sweep restocks when the last probe aboard went out, not only
// when it runs out with more to send: the count asked defaults to all
// aboard, so a sweep that waited for the next probe never restocked
// (a real call: five sweeps of 25 with restock on, each restocked by
// hand).
func TestProbeSweepRestocksWhenEmptied(t *testing.T) {
	var bought []any
	c := play(t, &memStore{}, branches, func(g *fakeGame) {
		g.probes, g.dock, g.credits = 2, 20, 10000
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
	v := c.runID(t, "probesweep", "2", "no", "no", "yes", "4000")
	if v.Note != "Sent 2 probes, saw 7 sectors. No traders seen. Restocked: 2 probes aboard." {
		t.Fatalf("note %q", v.Note)
	}
	if len(bought) != 1 || bought[0] != float64(2) {
		t.Errorf("bought %v, want 2 (6,000 credits over the 4,000 kept)", bought)
	}
	wantCommands(t, c.g, `probe {"sector":23}`, `probe {"sector":14}`, `move {"sector":20}`,
		`buy {"items":{"ether_probes":2}}`, `info {}`, `move {"sector":11}`)

	// Told not to, it leaves the tube empty.
	c = play(t, &memStore{}, branches, func(g *fakeGame) { g.probes, g.dock, g.credits = 2, 20, 10000 })
	if v := c.runID(t, "probesweep", "2", "no", "no", "no", "0"); strings.Contains(v.Note, "Restock") {
		t.Fatalf("restocked though told not to: %q", v.Note)
	}
}

// realUniverse is a real game's warps (testdata/sweep_warps.json: a TW
// Kelvin universe's TWDATA.DAT, warps only, which any player may plot),
// the ship at its StarDock, 387, where a real call launched 150 probes.
func realUniverse(t *testing.T) func(*fakeGame) {
	b, err := os.ReadFile("testdata/sweep_warps.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct{ Warps [][]int }
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return func(g *fakeGame) {
		g.here, g.dock, g.probes = 387, 387, 25
		g.warpMap = m.Warps
		g.warps = map[int][]int{}
		for i, ws := range m.Warps {
			g.warps[i+1] = ws
		}
	}
}

// Sweep after sweep from the same sector keeps finding sectors the
// player never saw, rather than re-sending the long courses through
// known space. In the real call (the player's notebook as it started,
// testdata/sweep_known.json) each sweep of 25 from the StarDock re-sent
// nearly the same courses, finding 78, 35, then 9, 1 and 0 sectors
// never seen, where 50 were in reach; the old weights do as badly here
// (81, 33, 18, 7).
func TestProbeSweepGoesElsewhere(t *testing.T) {
	real := realUniverse(t)
	// What the player had seen before the call, as their notebook says.
	b, err := os.ReadFile("testdata/sweep_known.json")
	if err != nil {
		t.Fatal(err)
	}
	var k struct{ Sectors []int }
	json.Unmarshal(b, &k)
	known := map[int]bool{}
	scanned := map[string]any{}
	for _, s := range k.Sectors {
		known[s] = true
		scanned[fmt.Sprint(s)] = map[string]any{"sector": s}
	}
	nb, _ := json.Marshal(map[string]any{"v": 1, "scanned": scanned})
	c := play(t, &memStore{b: nb}, real, func(g *fakeGame) {
		g.credits = 1_000_000
		g.pre = func(g *fakeGame, action string, args map[string]any, done map[string]any) ([]map[string]any, bool) {
			if action != "buy" {
				return nil, false
			}
			items, _ := args["items"].(map[string]any)
			n, _ := items["ether_probes"].(float64)
			g.probes += int(n)
			done["bought"] = []map[string]any{{"item": "ether_probes", "count": int(n)}}
			return nil, true
		}
	})
	// Four sweeps of 25 from the StarDock, restocking there between
	// them, as in the real call.
	var sweeps [][]string
	for i := range 4 {
		v := c.runID(t, "probesweep", "25", "no", "no", map[bool]string{true: "yes", false: "no"}[i < 3], "0")
		t.Logf("sweep %d: %s", i+1, v.Note)
		sweeps = append(sweeps, c.g.commands())
		c.g.forget()
	}

	var warps [][]int
	b, _ = os.ReadFile("testdata/sweep_warps.json")
	json.Unmarshal(b, &struct{ Warps *[][]int }{&warps})
	tree := probeplan.Courses(probeplan.Graph{Warps: append([][]int{nil}, warps...)}, 387)
	// Count what each sweep showed that the player had never seen.
	targets := func(cmds []string) []int {
		var out []int
		for _, cmd := range cmds {
			var a struct{ Sector int }
			if strings.HasPrefix(cmd, "probe ") && json.Unmarshal([]byte(strings.TrimPrefix(cmd, "probe ")), &a) == nil {
				out = append(out, a.Sector)
			}
		}
		return out
	}
	fresh := func(cmds []string) (n, wasted int) {
		for _, to := range targets(cmds) {
			m := 0
			for _, s := range tree.Path(to)[1:] {
				if !known[s] {
					m++
				}
				known[s] = true
			}
			n += m
			if m == 0 {
				wasted++
			}
		}
		return n, wasted
	}
	total := 0
	for i, cmds := range sweeps {
		n, w := fresh(cmds)
		total += n
		t.Logf("sweep %d: %d probes, %d sectors never seen before (%d probes showing none)", i+1, len(targets(cmds)), n, w)
		if len(targets(cmds)) != 25 {
			t.Errorf("sweep %d sent %d probes, want 25", i+1, len(targets(cmds)))
		}
	}
	// About 205 now (85, 49, 44, 26); the old weights found 139.
	if total < 190 {
		t.Errorf("four sweeps showed %d sectors never seen, want 200 or more", total)
	}
}
