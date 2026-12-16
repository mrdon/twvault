package assist_test

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/assist/probeplan"
)

var staleToday = time.Date(2031, 3, 4, 12, 0, 0, 0, time.UTC)

// day is a date as the notebook's shown_day keeps it: days since
// 1970-01-01.
func day(t time.Time) int {
	y, m, d := t.Date()
	return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

// staleNotebook is a notebook that has seen sectors, dated by shown
// (sector -> days before staleToday); nil shown: one from before days
// were kept.
func staleNotebook(seen []int, shown map[int]int) []byte {
	scanned := map[string]any{}
	for _, s := range seen {
		scanned[fmt.Sprint(s)] = map[string]any{"sector": s}
	}
	nb := map[string]any{"v": 1, "scanned": scanned}
	if shown != nil {
		days := map[string]int{}
		for s, ago := range shown {
			days[fmt.Sprint(s)] = day(staleToday) - ago
		}
		nb["helper"] = map[string]any{"shown_day": days}
	}
	b, _ := json.Marshal(nb)
	return b
}

const ageScript = `meta = {"name": "A"}
def main(a):
    return " ".join(["%d:%s" % (s, sector(s).age) for s in [11, 13, 14, 99]])
`

// The notebook keeps the day each sector was last displayed, a later
// call reads its age, and a notebook from before days were kept loads
// with its seen sectors' ages counted from then on.
func TestShownDaysKept(t *testing.T) {
	store := &memStore{b: staleNotebook([]int{13, 14}, nil)}
	opts := assist.Options{Scripts: scripts(ageScript), Today: staleToday}
	c := playStore(t, store, opts, branches)
	// 11 displayed now; 13 and 14 seen before days were kept: from today.
	if v := c.runID(t, "script:1"); v.Note != "11:0 13:0 14:0 99:None" {
		t.Fatalf("note %q", v.Note)
	}
	c.hangUp(t)
	if !strings.Contains(store.saved(), fmt.Sprintf(`"shown_day":{"11":%d}`, day(staleToday))) {
		t.Fatalf("notebook %s", store.saved())
	}

	opts.Today = staleToday.AddDate(0, 0, 4)
	c = playStore(t, store, opts, branches)
	c.g.reveal(14)
	// 11 and 14 displayed again; 13 last seen before the first call.
	if v := c.runID(t, "script:1"); v.Note != "11:0 13:4 14:0 99:None" {
		t.Fatalf("note %q", v.Note)
	}
}

const planScript = `meta = {"name": "P"}
def main(a):
    return str(probe_plan(1).targets[0].sector)
`

// Of two seen dead ends, probe_plan picks the one unwatched for days
// over one seen yesterday, though its arm is shorter; dated alike, the
// longer arm wins.
func TestProbePlanPrefersStaleDeadEnd(t *testing.T) {
	seen := []int{12, 13, 14, 20, 21, 22, 23}
	for _, tc := range []struct {
		shown map[int]int
		want  string
	}{
		{map[int]int{14: 3, 23: 1}, "14"},
		{map[int]int{14: 1, 23: 1}, "23"},
		{map[int]int{14: 5, 23: 0}, "14"},
	} {
		store := &memStore{b: staleNotebook(seen, tc.shown)}
		c := playStore(t, store, assist.Options{Scripts: scripts(planScript), Today: staleToday}, branches)
		if v := c.runID(t, "script:1"); v.Note != tc.want {
			t.Errorf("shown %v: probe to %q, want %s", tc.shown, v.Note, tc.want)
		}
	}
}

// On the real map, once the player has seen everything in reach (the
// hunting phase), a sweep goes back to the dead ends the player has not
// looked at for days, where traders park unseen. With every sector
// displayed today, a sweep of 25 from the StarDock sends its probes
// down the longest courses; ten of the dead ends it passed over,
// unwatched for five days, draw it back.
func TestProbeSweepVisitsStaleDeadEnds(t *testing.T) {
	var warps [][]int
	b, err := os.ReadFile("testdata/sweep_warps.json")
	if err != nil {
		t.Fatal(err)
	}
	json.Unmarshal(b, &struct{ Warps *[][]int }{&warps})
	tree := probeplan.Courses(probeplan.Graph{Warps: append([][]int{nil}, warps...)}, 387)
	var seen []int
	for s := 1; s <= len(warps); s++ {
		if len(tree.Path(s)) > 0 {
			seen = append(seen, s)
		}
	}

	sweep := func(stale map[int]bool) map[int]bool {
		shown := map[int]int{}
		for _, s := range seen {
			shown[s] = 0
			if stale[s] {
				shown[s] = 5
			}
		}
		store := &memStore{b: staleNotebook(seen, shown)}
		c := playStore(t, store, assist.Options{Today: staleToday}, realUniverse(t))
		c.runID(t, "probesweep", "25", "no", "no", "no", "0")
		out := map[int]bool{}
		for _, cmd := range c.g.commands() {
			var a struct{ Sector int }
			if strings.HasPrefix(cmd, "probe ") && json.Unmarshal([]byte(strings.TrimPrefix(cmd, "probe ")), &a) == nil {
				out[a.Sector] = true
			}
		}
		return out
	}
	before := sweep(nil)
	stale := map[int]bool{}
	for _, s := range seen {
		if len(stale) < 10 && len(warps[s-1]) == 1 && !before[s] && len(tree.Path(s)) > 1 {
			stale[s] = true
		}
	}
	if len(stale) < 10 {
		t.Fatalf("only %d dead ends the sweep passed over", len(stale))
	}
	after := sweep(stale)
	visited := 0
	for s := range stale {
		if after[s] {
			visited++
		}
	}
	t.Logf("%d sectors in reach; stale dead ends %v: %d of 10 probed", len(seen), stale, visited)
	if visited < 7 {
		t.Errorf("the sweep probed %d of 10 dead ends unwatched for days, want 7 or more", visited)
	}
}
