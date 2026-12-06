package world

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// Ferrengal's sector, as a captured day displayed it, is danger for
// good: not forgiven, not dared, and no course runs through it.
func TestFerrengalDeadly(t *testing.T) {
	w := replay(t, "day_shipyard.jsonl")
	if !w.Deadly(986) {
		t.Fatal("986 holds Ferrengal: not deadly")
	}
	delete(w.Avoids, 986)
	w.Dare(986)
	w.Date = w.Date.AddDate(0, 0, 30)
	w.Forgive()
	if !w.Unsafe(986) || !w.Danger[986] {
		t.Error("986 safe after a dare and a month")
	}
}

// Shown as an unowned planet with no fighters, in a scan, it is still
// danger.
func TestFerrengalBare(t *testing.T) {
	w := New()
	w.dangerFrom(&events.SectorView{Sector: 986, Planets: []events.Planet{{Name: "Ferrengal", Class: "M"}}})
	w.Scanned = map[int]*events.SectorView{986: {Sector: 986, Planets: []events.Planet{{Name: "Ferrengal"}}}}
	if !w.Danger[986] || !w.Unsafe(986) {
		t.Error("a bare Ferrengal is not danger")
	}
	if w.Deadly(987) {
		t.Error("987 is deadly")
	}
}
