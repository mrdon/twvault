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

// A planet scanner's list (docs/events.md planet_scan, as captured):
// each other trader's planet in the sector, looked at today; a blast
// the sector fired was not a planet's the list shows without a cannon;
// a shielded one counts as level 5 with a cannon at its worst; its own
// planet is no prize.
func TestScannedPrizes(t *testing.T) {
	w := New()
	w.Status.Trader = "Krell Raider"
	w.Date = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	w.Apply(events.TypeSector, []byte(`{"type":"sector","sector":301,"planets":[{"name":"Lone"},{"name":"Lone Two"},{"name":"Qzx Gun"},{"name":"Mine"}]}`))
	figs := 3000
	w.Status.Fighters = &figs
	w.Apply(events.TypeNotice, []byte(`{"type":"notice","kind":"quasar_blast","sector":301,"count":100}`))
	w.Apply(events.TypePlanetScan, []byte(`{"type":"planet_scan","sector":301,"planets":[
		{"number":4,"name":"Lone","owner":"Ann One","citadel":2,"fighters":1200,"military_reaction":50,"class":"M"},
		{"number":5,"name":"Lone Two","owner":"Ann One","citadel":0,"fighters":0,"military_reaction":0,"class":"M"},
		{"number":6,"name":"Qzx Gun","owner":"Ann One","citadel":4,"fighters":12345,"military_reaction":100,"qcannon_atmos":0,"class":"M"},
		{"number":8,"name":"Mine","owner":"Krell Raider","citadel":1,"fighters":0,"military_reaction":0,"class":"M"}]}`))
	w.Apply(events.TypePlanetScan, []byte(`{"type":"planet_scan","sector":302,"planets":[{"number":7,"name":"Shield Bay","citadel":0,"fighters":0,"military_reaction":0,"shielded":true}]}`))
	by := map[string]*Prize{}
	for _, p := range w.Prizes() {
		by[p.Name] = p
	}
	if p := by["Lone"]; p == nil || p.Looked != "2026-12-01" || p.Citadel != 2 || p.Fighters != 1200 || p.Military != 50 || p.Cannon || p.Blast != 0 || p.Number != 4 || p.Owner != "Ann One" {
		t.Errorf("Lone: %+v", p)
	}
	if p := by["Qzx Gun"]; p == nil || p.Citadel != 4 || !p.Cannon || p.Atmos != 0 || p.Fighters != 12345 {
		t.Errorf("Qzx Gun: %+v", p)
	}
	if p := by["Shield Bay"]; p == nil || !p.Shielded || p.Citadel != 5 || !p.Cannon || p.Atmos != 100 {
		t.Errorf("Shield Bay: %+v", p)
	}
	if p := by["Mine"]; p != nil && p.Looked != "" {
		t.Errorf("its own planet: %+v", p)
	}
	if p := by["Lone"]; p.Seen != "" || p.Treasury != 0 {
		t.Errorf("a scan shows no treasury: %+v", p)
	}
}
