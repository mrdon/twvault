package world

import (
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/events"
)

// The rival's planet, as a landing displayed it, projected a few days
// on: production, 4% a night and a finished build.
func TestEstate(t *testing.T) {
	w := New()
	w.Status.Trader = "Pat Builder"
	w.Date = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	w.Apply(events.TypeNotice, []byte(`{"type":"notice","kind":"planet_created","planet":"Pat Prime","sector":809}`))
	if len(w.Estate.Planets) != 1 || w.Estate.Capital != "Pat Prime" || w.Estate.CapitalSector != 809 {
		t.Fatalf("estate after genesis: %+v", w.Estate)
	}
	w.Apply(events.TypePlanet, []byte(`{"type":"planet","number":3,"sector":809,"name":"Pat Prime","owner":"Pat Builder","class":"M",
		"citadel":1,"treasury":500000,"building":"Combat Control Computer","build_days":2,
		"products":[{"product":"fuel_ore","colonists":100,"daily":33,"amount":10},{"product":"organics","colonists":125,"daily":17,"amount":0},
		{"product":"equipment","colonists":275,"daily":21,"amount":5}]}`))
	p := w.Landed()
	if p == nil || len(w.Estate.Planets) != 1 || p.Number != 3 || p.Population() != 500 {
		t.Fatalf("landed %+v, estate %+v", p, w.Estate.Planets)
	}
	w.Date = w.Date.AddDate(0, 0, 3)
	n := w.Now(p)
	if n.Citadel != 2 || n.BuildDays != 0 || n.Amount != [3]int{109, 51, 68} || n.Treasury != 562432 {
		t.Errorf("in 3 days: %+v", n)
	}
	// Someone else's planet in the same sector changes nothing.
	w.Apply(events.TypePlanet, []byte(`{"type":"planet","number":4,"sector":809,"name":"Other","owner":"Rex Raider"}`))
	if len(w.Estate.Planets) != 1 || w.Landed() != nil {
		t.Errorf("after another's planet: %+v", w.Estate.Planets)
	}
	// Landing on it showing another owner: lost.
	w.Apply(events.TypePlanet, []byte(`{"type":"planet","number":3,"sector":809,"name":"Pat Prime","owner":"Rex Raider"}`))
	if len(w.Estate.Planets) != 0 || len(w.Estate.Lost) != 1 {
		t.Errorf("after a claim: %+v", w.Estate)
	}
}

// Base sites from the warps seen (bubbles.go): a dead end (a bubble
// behind 20), two corridors, and 24, which 26 warps into one way: no
// site, its third way in is a back door.
func TestBaseSites(t *testing.T) {
	w := New()
	add := func(s int, warps ...int) {
		w.Sectors[s] = &events.Sector{SectorView: events.SectorView{Sector: s}, Warps: warps}
	}
	add(1, 20)
	add(20, 1, 21, 22, 23, 24)
	add(21, 20)     // a dead end: a bubble behind 20
	add(22, 20, 23) // two entrances
	add(23, 20, 22, 24)
	add(24, 23, 25)
	add(25, 24, 26) // two entrances
	add(26, 25, 27, 24)
	sites := w.BaseSites()
	got := map[int]Site{}
	for _, s := range sites {
		got[s.Sector] = s
	}
	if s := got[21]; !s.Bubble || s.Belief != 100 || s.FromSol != 2 || s.Entrances[0] != 20 {
		t.Errorf("21: %+v", s)
	}
	if s := got[22]; s.Bubble || len(s.Entrances) != 2 {
		t.Errorf("22: %+v", s)
	}
	if _, ok := got[24]; ok {
		t.Errorf("24 has a warp in from 26: %+v", sites)
	}
	if _, ok := got[25]; !ok {
		t.Errorf("25: %+v", got)
	}
	// A corridor on a space lane is no site: traders fly through it.
	w.Lanes = map[int]bool{25: true}
	w.Forget()
	for _, s := range w.BaseSites() {
		if s.Sector == 25 {
			t.Errorf("25 on a lane: %+v", s)
		}
	}
	w.Lanes = nil
	// A back door found by the test (hide.go) rules the site out.
	w.Backdoor = map[int]bool{20: true}
	w.Forget()
	for _, s := range w.BaseSites() {
		if s.Sector == 21 {
			t.Errorf("21 behind a back door: %+v", s)
		}
	}
}

// A short day is today's choice: tomorrow's memory doesn't keep it.
func TestRestingForgotten(t *testing.T) {
	w := New()
	w.Estate.Resting = true
	path := t.TempDir() + "/m.json"
	if err := w.Save(path); err != nil {
		t.Fatal(err)
	}
	w2 := New()
	if err := w2.Load(path); err != nil || w2.Estate.Resting {
		t.Errorf("resting remembered: %v", err)
	}
}

// Planets blown up: its own planet bust (the notice) forgets the planet
// and doesn't keep it as the capital; another trader's, read in the
// news, loses it.
func TestPlanetDestroyed(t *testing.T) {
	w := New()
	w.Status.Trader = "Cap Bust"
	w.Apply(events.TypeNotice, []byte(`{"type":"notice","kind":"planet_created","planet":"Dust 1","sector":230}`))
	w.Apply(events.TypeNotice, []byte(`{"type":"notice","kind":"planet_destroyed","planet":"Dust 1","sector":230}`))
	if len(w.Estate.Planets) != 0 || w.Estate.Capital != "" || len(w.Estate.Lost) != 0 {
		t.Fatalf("after a bust: %+v", w.Estate)
	}
	w.Apply(events.TypeNotice, []byte(`{"type":"notice","kind":"planet_created","planet":"Bust Prime","sector":300}`))
	w.Apply(events.TypeNews, []byte(`{"type":"news","kind":"planet_destroyed","who":"Cap Bust","planet":"Rock"}`))
	w.Apply(events.TypeNews, []byte(`{"type":"news","kind":"planet_destroyed","who":"Rex Raider","planet":"Bust Prime"}`))
	if len(w.Estate.Planets) != 0 || w.Estate.Capital != "Bust Prime" || len(w.Estate.Lost) != 1 {
		t.Errorf("after the news: %+v", w.Estate)
	}
}

// Waking in its citadel, the rival sees its planet before anything
// names it (capture 103d_citadel_wake): the planet is its own, landed
// on, not lost.
func TestEstateWake(t *testing.T) {
	w := New()
	w.Estate.Planets = []*Planet{{Number: 3, Sector: 117, Name: "Wes Home", Citadel: 2}}
	w.Apply(events.TypePlanet, []byte(`{"type":"planet","number":3,"sector":117,"name":"Wes Home","owner":"Wes Warp","class":"M","citadel":4}`))
	if p := w.Landed(); p == nil || len(w.Estate.Planets) != 1 || len(w.Estate.Lost) != 0 || p.Citadel != 4 {
		t.Errorf("landed %+v, estate %+v", p, w.Estate)
	}
	// One it doesn't know is still not taken for its own.
	w.Apply(events.TypePlanet, []byte(`{"type":"planet","number":5,"sector":117,"name":"Other","owner":"Rex Raider"}`))
	if len(w.Estate.Planets) != 1 || w.Landed() != nil {
		t.Errorf("another's planet: %+v", w.Estate.Planets)
	}
}

// A planet whose fighters stopped the rival is dropped as lost, and the
// rival keeps its other planet.
func TestLosePlanet(t *testing.T) {
	w := New()
	a, b := &Planet{Name: "Oro Prime", Sector: 10}, &Planet{Name: "Oro II", Sector: 20}
	w.Estate.Planets = []*Planet{a, b}
	w.LosePlanet(a)
	if len(w.Estate.Planets) != 1 || w.Estate.Planets[0] != b || len(w.Estate.Lost) != 1 || w.Estate.Lost[0] != "Oro Prime" {
		t.Errorf("planets %v, lost %v", w.Estate.Planets, w.Estate.Lost)
	}
}

// A corporation's planet is the trader's own once its corporation is
// known to be the planet's; another corporation's is not, and an own
// planet another corporation claimed is lost.
func TestEstateCorpPlanets(t *testing.T) {
	w := New()
	w.Status.Trader = "Pat Builder"
	corp := `{"type":"planet","number":7,"sector":20,"name":"Shared","owner":"Corp #2, Builders","owner_corp":2,"products":[]}`
	w.Apply(events.TypePlanet, []byte(corp))
	if len(w.Estate.Planets) != 0 {
		t.Fatalf("a corporation's planet, the trader's corporation unknown: %+v", w.Estate.Planets)
	}
	w.Apply(events.TypeStatus, []byte(`{"type":"status","corp":2}`))
	w.Apply(events.TypeStatus, []byte(`{"type":"status","turns":50}`)) // no corp line: still 2
	w.Apply(events.TypePlanet, []byte(corp))
	if len(w.Estate.Planets) != 1 || w.Estate.Planets[0].Corp != 2 || w.Landed() == nil {
		t.Fatalf("its corporation's planet: %+v", w.Estate.Planets)
	}
	w.Apply(events.TypePlanet, []byte(`{"type":"planet","number":7,"sector":20,"name":"Shared","owner":"Corp #3, Raiders","owner_corp":3,"products":[]}`))
	if len(w.Estate.Planets) != 0 || len(w.Estate.Lost) != 1 {
		t.Fatalf("claimed by another corporation: %+v", w.Estate)
	}
}
