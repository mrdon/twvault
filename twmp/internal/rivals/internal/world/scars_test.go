package world

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

func notice(t *testing.T, w *World, n events.Notice) {
	t.Helper()
	n.Type = events.TypeNotice
	b, err := json.Marshal(n)
	if err != nil {
		t.Fatal(err)
	}
	w.Apply(events.TypeNotice, b)
}

func ip(n int) *int { return &n }

// A sector where the ship died, or mines or offensive fighters hit it,
// stays danger across days, unlike a guarded sector (forgiven after
// GuardDays), and heals after ScarDays. Hits where the rival chose to
// fight, and every hit for a rival that doesn't heed scars, are none.
func TestScars(t *testing.T) {
	w := threatWorld()
	notice(t, w, events.Notice{Kind: "mine_hit", Sector: ip(519)})
	if w.Unsafe(519) {
		t.Fatal("a hunter's hit (HeedScars off) scarred 519")
	}
	w.HeedScars = true
	w.Dared = map[int]bool{446: true}
	notice(t, w, events.Notice{Kind: "attacked", Sector: ip(446)})
	notice(t, w, events.Notice{Kind: "mine_hit", Sector: ip(519)})
	notice(t, w, events.Notice{Kind: "ship_destroyed", Sector: ip(737)})
	if w.Scarred(446) || !w.Scarred(519) || !w.Scarred(737) || !w.Unsafe(737) {
		t.Fatalf("scars %v: want 519 and 737, not the dared 446", w.Scars)
	}
	if !w.Struck() || w.Shaken() {
		t.Errorf("one ship lost: struck %v (want true), shaken %v (want false)", w.Struck(), w.Shaken())
	}
	// Two days on: still danger, a guarded sector's forgiveness aside.
	w.Date = w.Date.AddDate(0, 0, 2)
	w.GuardSeen = map[int]string{519: day(w, 2)}
	if gone := w.Forgive(); len(gone) != 0 || !w.Unsafe(519) {
		t.Errorf("day 2: forgave %v, 519 unsafe %v", gone, w.Unsafe(519))
	}
	notice(t, w, events.Notice{Kind: "ship_destroyed"}) // a hunter's kill: no sector
	if !w.Shaken() {
		t.Errorf("two ships lost in three days: not shaken (%v)", w.Wrecks)
	}
	w.Date = w.Date.AddDate(0, 0, 9)
	gone := w.Forgive()
	if w.Unsafe(737) || w.Scarred(519) || w.Struck() || w.Shaken() {
		t.Errorf("day 11: forgave %v; 737 unsafe %v, struck %v, shaken %v", gone, w.Unsafe(737), w.Struck(), w.Shaken())
	}
}

// Mail of a raid on a planet names the raider; the most fighters a
// trader was seen with is kept after it moves on.
func TestRaidsAndArmed(t *testing.T) {
	w := threatWorld()
	notice(t, w, events.Notice{Kind: "planet_invaded", Planet: "Oro Prime", Who: "Tess"})
	if w.RaidedBy("Oro Prime") != "Tess" || w.RaidedBy("Oro II") != "" {
		t.Errorf("raids %v", w.Raids)
	}
	w.Estate.Planets = []*Planet{{Name: "Oro Prime", Sector: 11}, {Name: "Oro II", Sector: 12}}
	if !w.Raided(11) || w.Raided(12) {
		t.Errorf("raided sectors: 11 %v, 12 %v", w.Raided(11), w.Raided(12))
	}
	f := 3524
	w.see(&events.SectorView{Sector: 11, Traders: []events.Trader{{Name: "Tess", Fighters: &f, ShipType: "StarMaster"}}})
	w.see(&events.SectorView{Sector: 11})
	if w.Others["Tess"] != nil || w.SeenArmed("Tess") != 3524 {
		t.Errorf("Tess gone from 11: sighting %v, armed %d", w.Others["Tess"], w.SeenArmed("Tess"))
	}
}

// A treasury fears traders known to raid: evil ones, killers and
// attackers, with the most fighters seen, or WrongedThreat.
func TestKnownRaider(t *testing.T) {
	w := threatWorld()
	if n, f := w.KnownRaider(); n != "" || f != 0 {
		t.Fatalf("no one known: %s %d", n, f)
	}
	w.Standings = map[string]*Standing{"Good": {Alignment: 300}, "Thief": {Alignment: -20}}
	if n, f := w.KnownRaider(); n != "Thief" || f != 1000 {
		t.Errorf("an evil thief never seen armed: %s %d, want Thief 1000", n, f)
	}
	w.Killers = map[string]string{"Tess": day(w, 1)}
	w.Armed = map[string]*Armed{"Tess": {Fighters: 3524, Date: day(w, 3)}}
	if n, f := w.KnownRaider(); n != "Tess" || f != 3524 {
		t.Errorf("a killer seen with 3524: %s %d", n, f)
	}
}

// A StarMaster in the rankings is a raider only if evil, or seen at the
// planet: merchants and warlords fly them too.
func TestRaiderRanked(t *testing.T) {
	w := threatWorld()
	good, evil := 200, -40
	w.Ranks = map[string]events.Ranked{"Merch": {Name: "Merch", Alignment: &good, Ship: "Atomo Ind StarMaster"}}
	if n := w.RaiderRanked(11); n != "" {
		t.Errorf("a good StarMaster pilot elsewhere: %q", n)
	}
	w.Others = map[string]*Sighting{"Merch": {Sector: 11, Date: day(w, 1), ShipType: "Atomo Ind StarMaster"}}
	if n := w.RaiderRanked(11); n != "Merch" {
		t.Errorf("a StarMaster seen at the planet: %q", n)
	}
	w.Others = nil
	w.Ranks["Pirate"] = events.Ranked{Name: "Pirate", Alignment: &evil, Ship: "Merchant Freighter"}
	if n := w.RaiderRanked(11); n != "Pirate" {
		t.Errorf("an evil trader: %q", n)
	}
}

// The way to the rival's own planet crosses the fewest kept-out
// sectors; none when a clear way exists.
func TestWayIn(t *testing.T) {
	w := New()
	// 1 - 2 - 3 (planet), 1 - 4 - 5 - 3: 2 and 4 are danger.
	for s, warps := range map[int][]int{1: {2, 4}, 2: {1, 3}, 3: {2, 5}, 4: {1, 5}, 5: {4, 3}} {
		w.Sectors[s] = &events.Sector{SectorView: events.SectorView{Sector: s}, Warps: warps}
	}
	w.Here = 1
	w.Estate.Planets = []*Planet{{Name: "Home", Sector: 3}}
	w.Danger = map[int]bool{2: true, 4: true}
	if !w.HasPlanetIn(3) || w.HasPlanetIn(5) {
		t.Fatal("HasPlanetIn")
	}
	if got := w.WayIn(3); !slices.Equal(got, []int{2}) {
		t.Errorf("walled: way in %v, want [2]", got)
	}
	delete(w.Danger, 4)
	if got := w.WayIn(3); got != nil {
		t.Errorf("open by 4-5: way in %v", got)
	}
}
