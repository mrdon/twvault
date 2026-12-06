package world

import (
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/events"
)

// Its own planet's defences from the display, and another's cannon
// from its display and from the blasts it fired at the rival.
func TestDefences(t *testing.T) {
	w := New()
	w.Status.Trader = "Pat Builder"
	w.Date = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	w.Apply(events.TypePlanet, []byte(`{"type":"planet","number":3,"sector":809,"name":"Pat Prime","owner":"Pat Builder","class":"M",
		"citadel":5,"treasury":5,"military_reaction":35,"qcannon_power":80,"qcannon_atmos":70,"qcannon_sector":20,"planet_shields":50}`))
	if p := w.Landed(); p == nil || !p.Armed || p.Atmos != 70 || p.SectLvl != 20 || p.Military != 35 || p.Shields != 50 {
		t.Fatalf("own: %+v", p)
	}
	w.Apply(events.TypePlanet, []byte(`{"type":"planet","number":4,"sector":500,"name":"Fort","owner":"Rex Raider","class":"M",
		"citadel":3,"treasury":5,"military_reaction":0,"qcannon_power":45,"qcannon_atmos":100,"qcannon_sector":0}`))
	pr := w.OnPrize()
	if pr == nil || !pr.Cannon || pr.Fuel != 4500 || pr.Atmos != 100 {
		t.Fatalf("prize: %+v", pr)
	}
	// A blast entering a sector not seen before: marked with its display.
	figs := 3000
	w.Status.Fighters = &figs
	w.Apply(events.TypeNotice, []byte(`{"type":"notice","kind":"quasar_blast","sector":300,"count":900}`))
	w.Apply(events.TypeSector, []byte(`{"type":"sector","sector":300,"planets":[{"name":"Wes Home","class":"M"}]}`))
	var got *Prize
	for _, p := range w.Prizes() {
		if p.Name == "Wes Home" {
			got = p
		}
	}
	if got == nil || !got.Cannon || got.Blast != 900 || got.Deadly || w.Estate.Plunder.Blasted != 900 {
		t.Fatalf("blasted: %+v %+v", got, w.Estate.Plunder)
	}
	// One that destroyed the ship names no fighters.
	w.Apply(events.TypeNotice, []byte(`{"type":"notice","kind":"quasar_blast","sector":300}`))
	if !got.Deadly || got.Blast != 3000 || w.Estate.Plunder.Killed != 1 {
		t.Errorf("deadly: %+v", got)
	}
}
