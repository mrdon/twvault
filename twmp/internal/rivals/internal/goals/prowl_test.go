package goals

import (
	"slices"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// A prowl looks first where traders were seen in the last ThreatDays
// (not today: those are prey already, nor too long ago), an evil one
// before a nearer honest one.
func TestStaleSightingsFirst(t *testing.T) {
	w := world.New()
	w.Date = time.Date(2026, 12, 10, 20, 0, 0, 0, time.Local)
	day := func(ago int) string { return w.Date.AddDate(0, 0, -ago).Format(time.DateOnly) }
	w.Others = map[string]*world.Sighting{
		"Honest":  {Sector: 21, Date: day(1)},
		"Thief":   {Sector: 25, Date: day(2)},
		"Today":   {Sector: 20, Date: day(0)},
		"Too old": {Sector: 22, Date: day(9)},
	}
	neg := -300
	w.Ranks = map[string]events.Ranked{"Thief": {Name: "Thief", Alignment: &neg}}
	dist := map[int]int{20: 1, 21: 1, 22: 1, 25: 4}
	r := &agent.Rival{W: w, Logf: func(string, ...any) {}}
	looked := map[int]bool{}
	if s := stale(r, looked, dist); s != 25 {
		t.Fatalf("first look in %d, want the thief's 25", s)
	}
	looked[25] = true
	if s := stale(r, looked, dist); s != 21 {
		t.Fatalf("then %d, want 21", s)
	}
	looked[21] = true
	if s := stale(r, looked, dist); s != 0 {
		t.Errorf("then %d, want none", s)
	}
}

// A probe goes where its course shows the most not looked at today:
// past a trader seen lately rather than down an empty lane, and never
// through fighters, which destroy it.
func TestProbeDest(t *testing.T) {
	w := world.New()
	w.Date = time.Date(2026, 12, 10, 20, 0, 0, 0, time.Local)
	w.Here = 20
	w.Sectors = map[int]*events.Sector{
		20: {SectorView: events.SectorView{Sector: 20}, Warps: []int{21, 25}},
		21: {SectorView: events.SectorView{Sector: 21}, Warps: []int{22}},
		22: {SectorView: events.SectorView{Sector: 22}, Warps: []int{23}},
		25: {SectorView: events.SectorView{Sector: 25}, Warps: []int{26}},
	}
	w.Others = map[string]*world.Sighting{"Seen": {Sector: 26, Date: w.Date.AddDate(0, 0, -1).Format(time.DateOnly)}}
	r := &agent.Rival{W: w, Logf: func(string, ...any) {}}
	if d, route, _ := probeDest(r, map[int]bool{}); d != 26 || !slices.Equal(route, []int{25, 26}) {
		t.Fatalf("probe to %d by %v, want 26 by [25 26]", d, route)
	}
	if d, _, _ := probeDest(r, map[int]bool{25: true, 26: true}); d != 23 {
		t.Errorf("with 25 and 26 looked at, probe to %d, want 23", d)
	}
	// A probe died past 25 today: nothing is sent beyond it.
	w.Probe.End = map[int]string{25: w.Date.Format(time.DateOnly)}
	if d, _, _ := probeDest(r, map[int]bool{}); d != 25 {
		t.Errorf("with probes dying past 25, probe to %d, want 25", d)
	}
	w.Probe.End = nil
	w.Guards = map[int]world.Guard{25: {Owner: "x", Count: 1}}
	if d, route, _ := probeDest(r, map[int]bool{}); d != 23 || !slices.Equal(route, []int{21, 22, 23}) {
		t.Errorf("past guards in 25: probe to %d by %v, want 23 by [21 22 23]", d, route)
	}
}

// A probe that reported its expected course's start died entering the
// next sector on it.
func TestProbeLostAt(t *testing.T) {
	route := []int{21, 22, 23}
	for _, c := range []struct {
		got  []int
		want int
	}{{nil, 21}, {[]int{21}, 22}, {[]int{21, 22, 23}, 0}, {[]int{30}, 0}} {
		if s := lostAt(route, c.got); s != c.want {
			t.Errorf("lostAt(%v) = %d, want %d", c.got, s, c.want)
		}
	}
}
