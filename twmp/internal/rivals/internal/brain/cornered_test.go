package brain

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// boxWorld is the seed universe's dead end 981 (its only warp 346) and
// the way on to the StarDock in 593, with toll fighters in 346: the
// calibration season's walled-in trader.
func boxWorld() *world.World {
	w := world.New()
	warps := map[int][]int{981: {346}, 346: {715, 981, 255}, 715: {346, 593}, 255: {346, 593}, 593: {715, 255}}
	for s, ws := range warps {
		w.Sectors[s] = &events.Sector{SectorView: events.SectorView{Sector: s}, Warps: ws}
	}
	w.Here, w.Dock = 981, 593
	w.Danger = map[int]bool{346: true}
	w.Guards = map[int]world.Guard{346: {Owner: "Zed Wall", Count: 55}}
	return w
}

func TestBoxedWall(t *testing.T) {
	w := boxWorld()
	if !Boxed(w) {
		t.Fatal("981 behind a guarded 346 is not boxed")
	}
	if got := wall(w); got != 346 {
		t.Errorf("wall %d, want 346", got)
	}
	w.Dare(346)
	if Boxed(w) {
		t.Error("still boxed with 346 dared")
	}
}

// Mines can't be paid or fought: never the wall.
func TestBoxedMinedWall(t *testing.T) {
	w := boxWorld()
	w.Sectors[346].Mines = &events.Deployed{Count: 20, Owner: "Zed Wall"}
	if got := wall(w); got != 0 {
		t.Errorf("wall %d through mines, want none", got)
	}
}

// A rival out in open space is not boxed, whatever is guarded.
func TestNotBoxed(t *testing.T) {
	w := boxWorld()
	w.Here = 255
	if Boxed(w) {
		t.Error("255 next to the StarDock is boxed")
	}
}

// With no StarDock known, a new trader's few sectors are not a box
// while some are unexplored; once all are, and a wall stands, they are.
func TestBoxedNoDock(t *testing.T) {
	w := boxWorld()
	w.Dock = 0
	delete(w.Sectors, 593)
	w.Danger = nil
	if Boxed(w) {
		t.Error("boxed with 593 unexplored and nothing in the way")
	}
	w.Danger = map[int]bool{346: true}
	if !Boxed(w) {
		t.Error("981 behind a guarded 346 is not boxed")
	}
}

// A ship tries only a wall it can pay or fight, as last seen.
func TestBeatable(t *testing.T) {
	w := boxWorld()
	f, c := 100, int64(200)
	w.Status.Fighters, w.Status.Credits = &f, &c
	for _, tc := range []struct {
		g    world.Guard
		want bool
	}{
		{world.Guard{}, true},                              // never seen: one look
		{world.Guard{Count: 40, Mode: "toll"}, true},       // a 200 toll: all it has
		{world.Guard{Count: 66}, true},                     // 99 fighters to fight them (1.5 a guard, odds unknown)
		{world.Guard{Count: 67, Mode: "defensive"}, false}, // 101 to fight
		{world.Guard{Count: 40}, true},                     // the mode unseen: maybe a toll
		{world.Guard{Count: 67}, false},                    // 335 if a toll
		{world.Guard{Count: 67, Mode: "toll"}, false},
	} {
		if got := beatable(w, tc.g); got != tc.want {
			t.Errorf("%+v: %v, want %v", tc.g, got, tc.want)
		}
	}
}

// A wall's toll the credits aboard can't pay is beatable when a
// treasury in reach holds it: the rival draws it first.
func TestBeatableFromTreasury(t *testing.T) {
	w := boxWorld()
	f, c := 0, int64(100)
	w.Status.Fighters, w.Status.Credits = &f, &c
	g := world.Guard{Count: 60, Mode: "toll"}
	if beatable(w, g) {
		t.Fatal("a 300 toll beatable with 100 aboard and no treasury")
	}
	w.Estate.Planets = []*world.Planet{{Number: 7, Sector: 981, Name: "Home", Treasury: 2000000}}
	if !beatable(w, g) {
		t.Error("a 300 toll not beatable with 2M in a treasury in reach")
	}
	w.Estate.Planets[0].Sector = 593 // beyond the wall
	if beatable(w, g) {
		t.Error("a treasury beyond the wall paid it")
	}
}

// A wall where no guards were ever seen is a stale mark: dared, not a
// breakout.
func TestBoxedStaleWall(t *testing.T) {
	w := boxWorld()
	w.Guards = nil
	if Boxed(w) {
		t.Fatal("boxed by a danger mark with no guards seen")
	}
	if !w.Dared[346] {
		t.Error("the stale wall was not dared")
	}
}

// A sector the ship was destroyed in is never a wall, stale or not.
func TestBoxedNeverWhereItDied(t *testing.T) {
	w := boxWorld()
	w.Guards = nil
	w.Deaths = map[int]string{346: "2026-12-07"}
	if wall(w) != 0 {
		t.Errorf("wall %d where the ship died", wall(w))
	}
	Boxed(w)
	if w.Dared[346] {
		t.Error("dared the sector the ship died in")
	}
}
