package brain

import (
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/goals"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// joeAtLogin is Trader Joe on TW Kelvin the day Terra ran dry: in Sol
// with empty holds, his one planet short of colonists.
func joeAtLogin(t *testing.T) *agent.Rival {
	w := world.New()
	w.Date = time.Date(2026, 12, 13, 3, 47, 0, 0, time.UTC)
	holds, empty, sector, turns, fighters := 70, 69, 1, 1304, 400
	credits := int64(6310)
	w.Status.Holds, w.Status.HoldsEmpty, w.Status.Sector, w.Status.Turns = &holds, &empty, &sector, &turns
	w.Status.Credits, w.Status.Fighters = &credits, &fighters
	w.Here = 1
	w.Estate.Planets = []*world.Planet{{Number: 8, Sector: 586, Name: "Joe Prime", Citadel: 1,
		Colonists: [3]int{109, 136, 302}, Daily: [3]int{36, 19, 23}}}
	r := &agent.Rival{Name: "Trader Joe", W: w, P: agent.Presets["merchant"], Logf: t.Logf}
	if goals.WantColonize(w, r.P) == nil {
		t.Fatal("Joe wants no colonists to begin with")
	}
	return r
}

func daysAgo(w *world.World, n int) string {
	return w.Date.AddDate(0, 0, -n).Format(time.DateOnly)
}

// Once Terra is empty, the rest of the day goes to other goals: the
// day trades on, and the estate's spare turns never go back to Terra.
func TestTerraEmptyReplans(t *testing.T) {
	r := joeAtLogin(t)
	r.W.TerraRanDry()
	if _, ok := Builder()(r).(*goals.Trade); !ok {
		t.Fatal("Terra empty: the day doesn't trade on")
	}
	var e errands
	if _, ok := e.Estate.spare(r).(*goals.Colonize); ok {
		t.Error("Terra empty: spare turns go back to it")
	}
}

// Terra ran dry lately: the colonist trips go first thing, before the
// other errands, while the night's colonists are there.
func TestTerraContestedGoesEarly(t *testing.T) {
	r := joeAtLogin(t)
	var e errands
	if g := e.Estate.early(r); g != nil {
		t.Fatalf("Terra never ran dry, yet an early trip: %T", g)
	}
	r.W.Estate.TerraDry = []string{daysAgo(r.W, 1)}
	if _, ok := e.next(r).(*goals.Colonize); !ok {
		t.Fatal("Terra ran dry yesterday: no early colonist trip")
	}
	// Not once today's dried up too.
	r.W.TerraRanDry()
	if g := e.Estate.early(r); g != nil {
		t.Errorf("Terra dry today, yet an early trip")
	}
}

// Terra dry on most days: a trip or two, and no build day for colonists.
func TestTerraScarceFewerTrips(t *testing.T) {
	r := joeAtLogin(t)
	r.Focus = agent.Build
	var e errands
	full, _, _ := e.Estate.budget(r)
	r.W.Estate.TerraDry = []string{daysAgo(r.W, 4), daysAgo(r.W, 2), daysAgo(r.W, 1)}
	if !goals.TerraScarce(r.W) {
		t.Fatal("dry 3 of the last 5 days isn't scarce")
	}
	if trips, _, _ := e.Estate.budget(r); trips != knobs.K.TerraScarceTrips || full <= trips {
		t.Errorf("trips %d (from %d), want %d", trips, full, knobs.K.TerraScarceTrips)
	}
}

// The days are remembered once each, a week at most.
func TestTerraRanDryRemembered(t *testing.T) {
	w := world.New()
	w.Date = time.Date(2026, 12, 13, 3, 47, 0, 0, time.UTC)
	for i := 9; i >= 0; i-- {
		w.Estate.TerraDry = append(w.Estate.TerraDry, daysAgo(w, i))
	}
	w.TerraRanDry()
	w.TerraRanDry()
	if n := len(w.Estate.TerraDry); n != 7 {
		t.Errorf("remembered %d days, want 7: %v", n, w.Estate.TerraDry)
	}
	if n := w.TerraDryDays(5); n != 5 {
		t.Errorf("dry %d of the last 5 days, want 5", n)
	}
}
