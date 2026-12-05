package goals

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// A line of sectors: Sol (1) - 2 (FedSpace) - 20 - 21 - 22 - 23 - 24,
// the planet in 24.
func lineWorld() *world.World {
	w := world.New()
	chain := []int{1, 2, 20, 21, 22, 23, 24}
	for i, s := range chain {
		var ws []int
		if i > 0 {
			ws = append(ws, chain[i-1])
		}
		if i+1 < len(chain) {
			ws = append(ws, chain[i+1])
		}
		w.Sectors[s] = &events.Sector{SectorView: events.SectorView{Sector: s}, Warps: ws}
	}
	w.Status.ShipType = "Bitubo Imperial StarShip"
	w.Estate.Drive = true
	w.Estate.Planets = []*world.Planet{{Number: 3, Sector: 24, Name: "Oro Prime"}}
	return w
}

func TestGate(t *testing.T) {
	w := lineWorld()
	if g := w.Gate(); g != 20 {
		t.Errorf("gate %d, want 20: the nearest sector to Sol outside FedSpace", g)
	}
	w.Lanes = map[int]bool{20: true}
	if g := w.Gate(); g != 21 {
		t.Errorf("gate %d, want 21: 20 is on a lane, cleared nightly", g)
	}
}

func TestJumpTarget(t *testing.T) {
	defer func(k knobs.Knobs) { knobs.K = k }(knobs.K)
	knobs.K = knobs.Default
	w := lineWorld()
	w.Here = 1
	fuel := 30
	w.Status.Cargo = &events.Cargo{FuelOre: fuel}
	if s := jumpTarget(w, 24); s != 0 {
		t.Errorf("no beacon at the planet: jumped to %d", s)
	}
	w.MarkBeacon(24, 10)
	w.MarkBeacon(20, 10)
	if s := jumpTarget(w, 24); s != 24 {
		t.Errorf("Sol to the planet: %d, want 24", s)
	}
	w.Here = 24
	if s := jumpTarget(w, 1); s != 20 {
		t.Errorf("the planet to Sol: %d, want the gate", s)
	}
	w.Here = 22
	if s := jumpTarget(w, 24); s != 0 {
		t.Errorf("two hops: jumped to %d", s)
	}
	w.Here = 1
	fuel = 6
	w.Status.Cargo = &events.Cargo{FuelOre: fuel}
	if s := jumpTarget(w, 24); s != 0 {
		t.Errorf("6 fuel ore for 6 hops: jumped to %d", s)
	}
	w.Estate.Drive = false
	w.Status.Cargo = &events.Cargo{FuelOre: 30}
	if s := jumpTarget(w, 24); s != 0 {
		t.Errorf("no drive: jumped to %d", s)
	}
}

// Who goes for the ISS: builders, not careful vault keepers or hunters.
func TestStarShipStage(t *testing.T) {
	for name, want := range map[string]bool{"baron": true, "careful": false, "merchant": false, "pirate": false} {
		if got := starShipStage(agent.Presets[name]); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
