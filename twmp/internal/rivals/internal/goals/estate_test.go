package goals

import (
	"testing"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// Colonists go where the planet is short of its 20/25/55 split.
func TestSpread(t *testing.T) {
	if got := spread(world.Planet{}, 100, colonistShare); got != [3]int{20, 25, 55} {
		t.Errorf("empty planet: %v", got)
	}
	if got := spread(world.Planet{Colonists: [3]int{0, 0, 300}, Daily: [3]int{0, 0, 23}}, 100, colonistShare); got != [3]int{80, 20, 0} {
		t.Errorf("equipment-heavy planet: %v", got)
	}
	// Measured in a season: 1,619k equipment colonists made 29 a day.
	crowd := world.Planet{Colonists: [3]int{588, 735, 1619}, Daily: [3]int{196, 105, 29}}
	if got := spread(crowd, 100, marketShare); got != [3]int{100, 0, 0} {
		t.Errorf("equipment crowded: %v", got)
	}
	crowd.Daily = [3]int{50, 20, 29}
	if got := spread(crowd, 100, marketShare); got != [3]int{100, 0, 0} {
		t.Errorf("all crowded: %v, want the smallest group", got)
	}
}

// Who keeps money on a planet: builders, and careful non-hoarders.
func TestVaultMinded(t *testing.T) {
	for name, want := range map[string]bool{"merchant": false, "careful": true, "baron": true, "reckless": false, "pirate": false} {
		if got := VaultMinded(agent.Presets[name]); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// The cap limits deposits and asks for the excess back.
func TestToStashCap(t *testing.T) {
	defer func(k knobs.Knobs) { knobs.K = k }(knobs.K)
	w := world.New()
	c := int64(1_000_000)
	w.Status.Credits = &c
	w.Estate.Planets = []*world.Planet{{Number: 3, Treasury: 700_000}}
	knobs.K.TreasuryCap = 0
	if n := toStash(w); n != c-working(w) {
		t.Errorf("no cap: %d", n)
	}
	knobs.K.TreasuryCap = 800_000
	if n := toStash(w); n != 100_000 {
		t.Errorf("cap: %d", n)
	}
	knobs.K.TreasuryCap = 500_000
	if n := toStash(w); n != -200_000 {
		t.Errorf("over the cap: %d", n)
	}
}
