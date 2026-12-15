package world

import (
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/events"
)

// foundWorld is a rival with a level 1 planet in sector 809, made on
// December 1st, and fighters guarding 810.
func foundWorld(t *testing.T) (*World, *Planet) {
	t.Helper()
	w := New()
	w.Status.Trader = "Pat Builder"
	w.Date = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	w.Apply(events.TypeNotice, []byte(`{"type":"notice","kind":"planet_created","planet":"Pat Prime","sector":809}`))
	w.Apply(events.TypePlanet, []byte(`{"type":"planet","number":3,"sector":809,"name":"Pat Prime","owner":"Pat Builder","class":"M",
		"citadel":1,"treasury":400000,
		"products":[{"product":"fuel_ore","colonists":100,"daily":33,"amount":10},{"product":"organics","colonists":125,"daily":17,"amount":0},
		{"product":"equipment","colonists":275,"daily":21,"amount":5}]}`))
	w.Apply(events.TypeDone, []byte(`{"type":"done","action":"liftoff","ok":true}`))
	if len(w.Estate.Planets) != 1 {
		t.Fatalf("estate: %+v", w.Estate)
	}
	return w, w.Estate.Planets[0]
}

// The mail's signs that someone found the base: only in its sector,
// only by a trader (not the Ferrengi), and only since it was made.
func TestFound(t *testing.T) {
	notice := func(w *World, js string) { w.Apply(events.TypeNotice, []byte(js)) }
	cases := []struct {
		name  string
		js    string
		found bool
		who   string
	}{
		{"mines in its sector", `{"type":"notice","kind":"mines_detonated","sector":809,"count":40,"who":"Rex Raider"}`, true, "Rex Raider"},
		{"sector fighters destroyed", `{"type":"notice","kind":"fighters_destroyed","sector":809,"count":15,"who":"Rex Raider"}`, true, "Rex Raider"},
		{"sector fighters lost attacking", `{"type":"notice","kind":"fighters_lost","sector":809,"count":15,"who":"Rex Raider"}`, true, "Rex Raider"},
		{"a ship reported entering", `{"type":"notice","kind":"entered_sector","sector":809,"who":"Rex Raider"}`, true, "Rex Raider"},
		{"the planet attacked", `{"type":"notice","kind":"fighters_destroyed","planet":"Pat Prime","count":15,"who":"Rex Raider"}`, true, "Rex Raider"},
		{"the planet invaded", `{"type":"notice","kind":"planet_invaded","planet":"Pat Prime","who":"Rex Raider"}`, true, "Rex Raider"},
		{"fighters elsewhere", `{"type":"notice","kind":"fighters_destroyed","sector":810,"count":15,"who":"Rex Raider"}`, false, ""},
		{"the Ferrengi", `{"type":"notice","kind":"fighters_destroyed","sector":809,"count":15,"who":"Ferrengi Assault Trader"}`, false, ""},
		{"the ship's own fighters", `{"type":"notice","kind":"fighters_destroyed","count":15,"who":"Rex Raider"}`, false, ""},
		{"a space lane", `{"type":"notice","kind":"lane_cleared","sector":809,"count":15,"product":"fighters"}`, false, ""},
	}
	for _, c := range cases {
		w, pl := foundWorld(t)
		notice(w, c.js)
		if who, ok := w.Found(pl); ok != c.found || who != c.who {
			t.Errorf("%s: found %v by %q", c.name, ok, who)
		}
	}
	// A sign from before the planet was made says nothing of it.
	w, pl := foundWorld(t)
	notice(w, `{"type":"notice","kind":"mines_detonated","sector":809,"count":40,"who":"Rex Raider"}`)
	pl.Made = "2026-12-02"
	if _, ok := w.Found(pl); ok {
		t.Errorf("a sign older than the planet counted")
	}
}

// Its planet claimed while it was away: found, and the sector is
// burned for a new base.
func TestFoundClaimed(t *testing.T) {
	w, _ := foundWorld(t)
	w.Date = w.Date.AddDate(0, 0, 2)
	w.Apply(events.TypePlanet, []byte(`{"type":"planet","number":3,"sector":809,"name":"Pat Prime","owner":"Rex Raider"}`))
	if r := w.Estate.Intruded[809]; r == nil || r.Who != "Rex Raider" {
		t.Fatalf("intruded: %+v", w.Estate.Intruded)
	}
	w.Sectors[809] = &events.Sector{SectorView: events.SectorView{Sector: 809}, Warps: []int{808}}
	w.Sectors[808] = &events.Sector{SectorView: events.SectorView{Sector: 808}, Warps: []int{807, 809}}
	w.Sectors[807] = &events.Sector{SectorView: events.SectorView{Sector: 807}, Warps: []int{806, 808}}
	if !w.Burned(807, 2) || w.Burned(806, 2) {
		t.Errorf("burned 807 %v, 806 %v", w.Burned(807, 2), w.Burned(806, 2))
	}
}

// An abandoned planet leaves the estate but stays the rival's: landing
// on it updates its record (no new estate planet), it is no prize, and
// once it shows another owner it is lost and a prize like any other.
func TestAbandon(t *testing.T) {
	w, pl := foundWorld(t)
	w.Date = w.Date.AddDate(0, 0, 1)
	w.Abandon(pl, "found by Rex Raider")
	e := &w.Estate
	if len(e.Planets) != 0 || len(e.Abandoned) != 1 || !pl.Strip || pl.Treasury != 416000 || pl.Left != "2026-12-02" {
		t.Fatalf("abandoned: planets %v, abandoned %+v", e.Planets, pl)
	}
	if w.Treasuries() != 0 {
		t.Errorf("an abandoned treasury counted: %d", w.Treasuries())
	}
	w.Apply(events.TypePlanet, []byte(`{"type":"planet","number":3,"sector":809,"name":"Pat Prime","owner":"Pat Builder","citadel":1,"treasury":416000}`))
	if len(e.Planets) != 0 || w.Landed() != pl {
		t.Errorf("landed on it: planets %v, landed %v", e.Planets, w.Landed())
	}
	w.Apply(events.TypeDone, []byte(`{"type":"done","action":"liftoff","ok":true}`))
	w.Sectors[809] = &events.Sector{SectorView: events.SectorView{Sector: 809, Planets: []events.Planet{{Name: "Pat Prime"}}}}
	if ps := w.Prizes(); len(ps) != 0 {
		t.Errorf("its own abandoned planet a prize: %+v", ps[0])
	}
	// Its fighters stop the rival: someone claimed it and guards it.
	w.Here = 809
	w.Apply(events.TypeEncounter, []byte(`{"type":"encounter","kind":"planet","sector":809,"planet":"Pat Prime","fighters":800}`))
	if len(e.Abandoned) != 0 || len(e.Lost) != 1 {
		t.Fatalf("after the encounter: abandoned %v, lost %v", e.Abandoned, e.Lost)
	}
	if ps := w.Prizes(); len(ps) != 1 || ps[0].Fighters != 800 {
		t.Errorf("prizes: %+v", ps)
	}
}
