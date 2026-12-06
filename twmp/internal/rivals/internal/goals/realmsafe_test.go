package goals

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// A warlord that knows of no raider keeps its usual keep and parks
// nowhere special; one that saw a pirate armed keeps half the pirate's
// fighters for its night guards and sleeps in the sector of its realm
// whose ways in are its own stacks.
func TestRealmBed(t *testing.T) {
	w := realmWorld()
	for _, s := range []int{20, 21, 22, 30, 31, 32, 33} {
		w.Claim(s, 50)
	}
	if RealmWary(w, warlord) || RealmBed(w, warlord) != 0 || RealmReserve(w, warlord) != 0 {
		t.Fatal("wary with no one about")
	}
	w.Others = map[string]*world.Sighting{"Tess": {Sector: 25, Date: "2026-12-10", Fighters: 600, ShipType: "Markham Space Tech StarMaster"}}
	if RealmWary(w, warlord) {
		t.Fatal("wary of an armed stranger: merchants arm too")
	}
	bad := -40
	w.Ranks = map[string]events.Ranked{"Tess": {Name: "Tess", Alignment: &bad}}
	if !RealmWary(w, warlord) {
		t.Fatal("not wary of an evil trader")
	}
	// Known to raid, it counts for WrongedThreat (1,000) at least: half
	// of that, but no more than half the ship's 750.
	if got := RealmReserve(w, warlord); got != 375 {
		t.Errorf("reserve %d, want 375", got)
	}
	if got := realmKeep(w, warlord); got != 375 {
		t.Errorf("keep %d, want the reserve, 375", got)
	}
	// 32's neighbours (31, 33) are both held, and 33 is a dead end
	// behind it; 30 and 31 are its pair, where it is seen by day; 22
	// borders 25 (the stranger's fighters).
	w.Here = 30
	if got := RealmBed(w, warlord); got != 32 {
		t.Errorf("bed %d, want 32", got)
	}
	w.Here = 20 // 32 is 5 moves away: too far
	if got := RealmBed(w, warlord); got == 32 || got == 33 {
		t.Errorf("bed %d, beyond the hops", got)
	}
	if RealmStay(w, 32) != 50 || RealmStayMode(w, warlord, 32) != "toll" || RealmStayMode(w, warlord, 25) != "" {
		t.Error("the claim doesn't stay when the guards go back aboard")
	}
}
