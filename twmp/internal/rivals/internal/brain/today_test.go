package brain

import (
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// A later slice of the same game day carries on the day: its focus,
// errands and hunt, with the night's acts open again; the next game
// day starts over.
func TestTodayCarriesOn(t *testing.T) {
	w := world.New()
	w.Date = time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	r := &agent.Rival{W: w, Logf: t.Logf}
	day := &today{Focus: agent.Raid, Breaks: 1}
	day.Errands.Shops, day.Errands.Banks, day.Errands.Estate.Parked = 2, 1, true
	day.Raider = raiderDay{Hunted: true, ArmFor: "Krell", Left: 12}
	keep(r, day)

	got := resume(r)
	if got.Focus != agent.Raid || got.Breaks != 1 || got.Errands.Shops != 2 || got.Raider != day.Raider {
		t.Errorf("resumed %+v, want %+v", got, day)
	}
	if got.Errands.Banks != 0 || got.Errands.Estate.Parked {
		t.Errorf("the night's acts aren't open again: banks %d, parked %v", got.Errands.Banks, got.Errands.Estate.Parked)
	}

	w.Date = w.Date.AddDate(0, 0, 1)
	if got := resume(r); got.Focus != "" || got.Errands.Shops != 0 || got.Raider.Hunted {
		t.Errorf("a new day carried on yesterday: %+v", got)
	}

	// A day that chose no focus keeps nothing.
	w.Plan, w.PlanDate = nil, ""
	keep(r, &today{})
	if w.Plan != nil {
		t.Error("a day without a focus was kept")
	}
}

// A raider hunts first thing in the day's first slice, and not again
// in a later slice of the same day.
func TestRaiderHuntsOncePerDay(t *testing.T) {
	first := func(day *today) string {
		w := world.New()
		f, turns := 5000, 900
		w.Status.Fighters, w.Status.Turns = &f, &turns
		w.StartDay()
		r := &agent.Rival{W: w, P: agent.Presets["pirate"], Logf: t.Logf}
		if g := raider(day)(r); g != nil {
			return g.Name()
		}
		return ""
	}
	if got := first(&today{Focus: agent.Raid}); got != "hunt" {
		t.Fatalf("the day's first slice, armed: %q first, want hunt", got)
	}
	if got := first(&today{Focus: agent.Raid, Raider: raiderDay{Hunted: true}}); got == "hunt" {
		t.Error("hunted again in a later slice of the day")
	}
}
