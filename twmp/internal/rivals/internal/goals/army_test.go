package goals

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// huntingWorld is a pirate in a StarMaster with 2,500 fighters and
// 2M aboard that saw a thief's StarMaster (2,000 fighters) today.
func huntingWorld() *world.World {
	w := warWorld("Corp StarMaster", 2000000)
	w.Date = mustDate("2026-12-04")
	gear(w, 70, 2500, 1000, 5000)
	w.Others = map[string]*world.Sighting{
		"Thief":    {Sector: 400, Date: "2026-12-04", Fighters: 2000, ShipType: "Markham StarMaster"},
		"Merchant": {Sector: 401, Date: "2026-12-04", Fighters: 300, ShipType: "Merchant Freighter"},
	}
	evil := -500
	w.Ranks = map[string]events.Ranked{"Thief": {Name: "Thief", Alignment: &evil}}
	return w
}

// The army is sized to the best prey known: a thief's 2,000 fighters
// and 1,000 shields need about 4,100 from a StarMaster, past the old
// flat 2,500.
func TestArmyForQuarry(t *testing.T) {
	w := huntingWorld()
	q, ok := quarry(w)
	if !ok || q.Name != "Thief" {
		t.Fatalf("quarry %+v, want the thief (evil: cash aboard)", q)
	}
	sm, _ := CurrentShip(w)
	if got := wantArmy(w, pirate, sm); got < 4100 || got > 4200 {
		t.Errorf("army for the thief %d, want about 4,120", got)
	}
	if got := Shopping(w, pirate)["fighters"]; got+2500 < 4100 {
		t.Errorf("bought %d fighters, want up to about 4,120 aboard", got)
	}
	// With no prey known, the floor.
	w.Others = nil
	if got := wantArmy(w, pirate, sm); got != armyFloor(pirate) {
		t.Errorf("army with no prey %d, want the floor %d", got, armyFloor(pirate))
	}
}

// Behind 2,000 guards the thief needs more than a StarMaster carries:
// a pirate goes up to a BattleShip; in a game with photons, to a
// Missile Frigate, whose photon puts the guards out of action.
func TestShipForQuarry(t *testing.T) {
	w := huntingWorld()
	if s, ok := NextShip(w, pirate); ok {
		t.Errorf("an unguarded thief: next ship %q, want to keep the StarMaster", s.Class)
	}
	w.Guards = map[int]world.Guard{400: {Owner: "Thief", Count: 2000}}
	if s, _ := NextShip(w, pirate); s.Class != "BattleShip" {
		t.Errorf("a guarded thief: next ship %q, want BattleShip", s.Class)
	}
	w.PhotonWave = 2
	mf := w.Ships[3]
	mf.PhotonMissiles = true
	w.Ships[3] = mf
	if s, _ := NextShip(w, pirate); s.Class != "Missile Frigate" {
		t.Errorf("a guarded thief, photons on: next ship %q, want Missile Frigate", s.Class)
	}
}

// After an attack that killed fighters the target's shields are gone:
// 919 fighters left on a thief's StarMaster need about 1,380, not the
// 2,450 counting 1,000 shields, so a pirate with 2,121 fights on.
func TestBareTarget(t *testing.T) {
	w := huntingWorld()
	thief := world.Prey{Name: "Thief", Fighters: 919, ShipType: "Markham StarMaster"}
	if got := need(w, thief); got < 2400 {
		t.Errorf("need with shields %d, want about 2,450", got)
	}
	thief.Bare = true
	if got := need(w, thief); got > 1400 {
		t.Errorf("need with the shields gone %d, want about 1,380", got)
	}
}

// A pirate that filled a BattleShip for a guarded thief keeps it when
// the thief is next seen unguarded: a StarMaster can't hold its army.
func TestKeepsArmyShip(t *testing.T) {
	w := huntingWorld()
	w.Status.ShipType = "Corp BattleShip"
	gear(w, 80, 4900, 750, 10000)
	if s, ok := NextShip(w, pirate); ok {
		t.Errorf("next ship %q, want to keep the BattleShip and its 4,900 fighters", s.Class)
	}
}
