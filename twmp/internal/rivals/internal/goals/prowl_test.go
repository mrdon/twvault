package goals

import (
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
