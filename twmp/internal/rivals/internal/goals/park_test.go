package goals

import (
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

var menacing = []events.ShipSpec{
	{Number: 10, Class: "Havoc GunStar", Cost: 29500, MinHolds: 20, MaxHolds: 40, MovesPerDay: 313, MaxFighters: 3000, FightersPerAttack: 1500},
	{Number: 11, Class: "StarMaster", Cost: 48000, MinHolds: 20, MaxHolds: 70, MovesPerDay: 333, MaxFighters: 5000, FightersPerAttack: 2000},
}

// cautious is a merchant whose Defend and Boldness give it Caution c.
func cautious(c int) agent.Persona {
	p := agent.Presets["merchant"]
	p.Defend, p.Boldness = c, 10-c
	return p
}

// threatened is a rival in a Freighter (300 fighters at most) that saw
// a StarMaster with 1,500 fighters yesterday, or saw nothing.
func threatened(threat bool) *world.World {
	w := shipWorld("Murene Merchant Freighter", 300000)
	for _, s := range menacing {
		w.Ships[s.Number] = s
	}
	w.Ships[8] = events.ShipSpec{Number: 8, Class: "Merchant Freighter", Cost: 36200, MinHolds: 30, MaxHolds: 60, MovesPerDay: 375, MaxFighters: 300, FightersPerAttack: 100}
	w.Date = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	if threat {
		w.Others = map[string]*world.Sighting{"Krell": {Sector: 99, Date: "2026-12-09", Fighters: 1500, ShipType: "Atomo Ind StarMaster"}}
	}
	return w
}

// Under threat a very careful rival leaves its Freighter for a ship
// that can carry its defence; a merchant keeps it; nobody changes with
// no threat, however careful.
func TestShipUnderThreat(t *testing.T) {
	if s, ok := NextShip(threatened(true), cautious(9)); !ok || s.Class != "StarMaster" {
		t.Errorf("careful under threat: next ship %q %v, want StarMaster", s.Class, ok)
	}
	if BestShip(threatened(true), cautious(9)) {
		t.Error("careful under threat: a Freighter isn't its best ship")
	}
	if s, ok := NextShip(threatened(true), cautious(4)); ok {
		t.Errorf("merchant under threat: next ship %q, want to keep the Freighter", s.Class)
	}
	for _, c := range []int{0, 9} {
		if s, ok := NextShip(threatened(false), cautious(c)); ok {
			t.Errorf("caution %d, no threat: next ship %q", c, s.Class)
		}
	}
	// Once in a StarMaster it stays when the threat is gone: the
	// Freighter isn't a clear enough gain to go back.
	w := threatened(false)
	w.Status.ShipType = "Atomo Ind StarMaster"
	if s, ok := NextShip(w, cautious(9)); ok {
		t.Errorf("StarMaster, threat gone: next ship %q", s.Class)
	}
}

func gear(w *world.World, holds, fighters, shields, maxF int) {
	w.Status.Holds, w.Status.Fighters, w.Status.Shields = &holds, &fighters, &shields
	w.Status.ShipLimits = &events.ShipLimits{Holds: holds, Fighters: maxF, Shields: 1000}
	w.Dock = 500 // a StarDock with bank room: a rival not in its best ship saves
}

// Under threat a careful rival buys fighters against it even while it
// saves for a ship; with no threat it buys none while saving.
func TestDefenceShopping(t *testing.T) {
	w := threatened(true)
	w.Status.ShipType = "Atomo Ind StarMaster"
	c := int64(90000) // under a careful rival's cloak line (cloak.go)
	w.Status.Credits = &c
	gear(w, 70, 100, 300, 5000)
	if got := DefenceFighters(w, agent.Presets["careful"], 5000); got != 1350 {
		t.Errorf("defence fighters %d, want 9/10 of 1500", got)
	}
	c = 500000 // rich and hunted: an army (richFighters)
	if got := DefenceFighters(w, agent.Presets["careful"], 5000); got != 4500 {
		t.Errorf("rich: defence fighters %d, want 4500", got)
	}
	if got := Shopping(w, agent.Presets["careful"])["fighters"]; got < 1250 {
		t.Errorf("careful buys %d fighters, want at least 1250", got)
	}
	w = threatened(false)
	w.Status.ShipType = "Atomo Ind Merchant Cruiser" // saving for a Freighter
	gear(w, 75, 0, 300, 2500)
	if got := Shopping(w, agent.Presets["careful"])["fighters"]; got != 0 {
		t.Errorf("no threat, saving: bought %d fighters", got)
	}
	w = threatened(true)
	gear(w, 60, 0, 300, 300)
	if got := DefenceFighters(w, cautious(0), 300); got != 0 {
		t.Errorf("reckless: defence fighters %d", got)
	}
}

// A careful rival parks when threatened, or on a defend day, and its
// turns are down to the trip; a reckless one, or one with no threat on
// another day, never does.
func TestWantPark(t *testing.T) {
	turns := func(w *world.World, n int) *world.World { w.Status.Turns = &n; return w }
	if !WantPark(&agent.Rival{W: turns(threatened(true), 15), P: cautious(9)}) {
		t.Error("careful, threatened, 15 turns left: should park")
	}
	if WantPark(&agent.Rival{W: turns(threatened(true), 60), P: cautious(9)}) {
		t.Error("60 turns left: too early to park")
	}
	if WantPark(&agent.Rival{W: turns(threatened(true), 5), P: cautious(0)}) || WantPark(&agent.Rival{W: turns(threatened(false), 5), P: cautious(9)}) {
		t.Error("reckless or unthreatened: no parking")
	}
	if !WantPark(&agent.Rival{W: turns(threatened(false), 5), P: cautious(9), Focus: agent.Defend}) {
		t.Error("careful on a defend day: should park with no threat")
	}
}

// A wary rival parks overnight beside its planet below citadel level 2
// (no one lands while its ship is there): when its turns are down to
// the trip, even past its usual parking hops; not at level 2 (it
// sleeps in the citadel), nor where it keeps out of. Unthreatened, it
// doesn't park.
func TestWatchPlanet(t *testing.T) {
	watch := func(level, turns int, edit func(*world.World)) (*world.Planet, bool) {
		w := lineWorld() // planet 3 in 24, six moves from 1
		w.Here = 1
		w.Estate.Planets[0].Citadel = level
		w.Status.Turns = &turns
		f := minGuards
		w.Status.Fighters = &f
		if edit != nil {
			edit(w)
		}
		return Watch(w), WantPark(&agent.Rival{W: w, P: cautious(3), Focus: agent.Defend})
	}
	if pl, park := watch(0, 20, nil); pl == nil || pl.Sector != 24 || !park {
		t.Errorf("level 0, 20 turns: watch %v park %v, want 24 and park", pl, park)
	}
	if pl, park := watch(1, 100, nil); pl == nil || park {
		t.Errorf("level 1, 100 turns: watch %v park %v, want 24 but not yet", pl, park)
	}
	w := lineWorld()
	w.Here, w.Status.Turns = 1, new(20)
	if WantPark(&agent.Rival{W: w, P: cautious(3)}) {
		t.Error("unthreatened: parks")
	}
	if _, park := watch(0, 20, func(w *world.World) { w.Status.Fighters = new(0) }); park {
		t.Error("no guards to leave: parks near by, not 6 moves off beside the planet")
	}
	if pl, _ := watch(2, 20, nil); pl != nil {
		t.Error("level 2: the planet's fighters guard it")
	}
	if pl, _ := watch(0, 5, nil); pl != nil {
		t.Error("6 moves away with 5 turns: out of reach")
	}
	if pl, _ := watch(0, 20, func(w *world.World) { w.Danger = map[int]bool{24: true} }); pl != nil {
		t.Error("24 is unsafe: not parking there")
	}
	if pl, _ := watch(0, 20, func(w *world.World) { w.Danger = map[int]bool{22: true} }); pl != nil {
		t.Error("the way to 24 is unsafe: not parking there")
	}
}

// Park goes to the planet's sector, with no back door test.
func TestParkBesidePlanet(t *testing.T) {
	w := lineWorld()
	w.Here = 1
	n, f := 20, minGuards
	w.Status.Turns, w.Status.Fighters = &n, &f
	g := &Park{}
	r := &agent.Rival{W: w, P: cautious(0), Focus: agent.Defend, Logf: func(string, ...any) {}}
	if _, err := g.Step(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	if g.spot != 24 || !g.watch || !g.tested {
		t.Errorf("spot %d watch %v tested %v, want 24 beside the planet, untested", g.spot, g.watch, g.tested)
	}
}

// With no deed seen, a merchant still parks for the night from the
// second day at a table of four, or with an evil trader in the
// rankings; not on the first day, at a table of three, nor a hunter.
func TestHostileTablePark(t *testing.T) {
	table := func(n int, later bool, evil bool) *world.World {
		w := threatened(false)
		left := 10
		w.Status.Turns = &left
		w.Standings = map[string]*world.Standing{}
		for i := range n {
			s := &world.Standing{Experience: 100, Alignment: 50, Date: "2026-12-10"}
			if later {
				s.PrevDate = "2026-12-09"
			}
			if evil && i == 0 {
				s.Alignment = -100
			}
			w.Standings[string(rune('A'+i))] = s
		}
		return w
	}
	m := agent.Presets["merchant"]
	if !WantPark(&agent.Rival{W: table(3, true, false), P: m}) {
		t.Error("table of 4, day 2: should park")
	}
	if WantPark(&agent.Rival{W: table(3, false, false), P: m}) {
		t.Error("table of 4, day 1: no parking")
	}
	if WantPark(&agent.Rival{W: table(2, true, false), P: m}) {
		t.Error("table of 3: no parking")
	}
	if !WantPark(&agent.Rival{W: table(1, false, true), P: m}) {
		t.Error("an evil trader ranked: should park")
	}
	if WantPark(&agent.Rival{W: table(3, true, true), P: agent.Presets["pirate"]}) {
		t.Error("a hunter: no parking for the table")
	}
}

// An escape pod under threat buys holds, not fighters, and judges a
// hold by a pod's price, not the lost ship's. Careful Carl on TW
// Kelvin, podded by a player with 1,813 credits and 1,401 remembered
// for a hold, bought fighters three times and traded a day in one
// hold for 8,000; buying the pod's holds, he bought a ship that day.
func TestPodBuysHolds(t *testing.T) {
	w := threatened(true)
	w.Status.ShipType = "Provornyy *** Escape Pod ***"
	c := int64(1813)
	w.Status.Credits = &c
	holds, fighters, shields := 1, 1, 30
	w.Status.Holds, w.Status.Fighters, w.Status.Shields = &holds, &fighters, &shields
	w.Status.ShipLimits = &events.ShipLimits{Holds: 5, Fighters: 50, Shields: 50}
	w.Prices = map[string]int{"holds": 1401, "fighters": 160}
	if !w.InPod() {
		t.Fatal("not in a pod")
	}
	got := Shopping(w, agent.Presets["careful"])
	if got["holds"] < 1 || got["fighters"] > 0 || got["shields"] > 0 {
		t.Errorf("pod under threat shops %v, want holds only", got)
	}
}
