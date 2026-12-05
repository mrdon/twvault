package goals

import (
	"testing"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
)

// The merchant preset, unjittered, plays by the knobs themselves:
// personas lean the tuned numbers rather than replace them.
func TestMerchantPlaysByTheKnobs(t *testing.T) {
	k := knobs.K
	r := &agent.Rival{P: agent.Presets["merchant"], Focus: agent.Trade}
	f, s := gearSplit(r.P)
	for _, c := range []struct {
		name      string
		got, want int
	}{
		{"pairsWanted", pairsWanted(r), k.PairsWanted},
		{"exploreMoves", exploreMoves(r), k.ExploreMoves},
		{"exploreBelow", exploreBelow(r), k.ExploreBelow},
		{"pickWithin", pickWithin(r), k.PickWithin},
		{"gearSpend", gearSpend(r.P), 100 / k.GearShare},
		{"gearSplit", f, s},
		{"shieldFloor", shieldFloor(r.P), k.ShieldFloor},
		{"ScoutTurns", ScoutTurns(r), k.ScoutTurns},
	} {
		if c.got != c.want {
			t.Errorf("%s: %d, want %d", c.name, c.got, c.want)
		}
	}
}

// A pirate and a baron lean the same knobs their own ways.
func TestPersonasLeanTheKnobs(t *testing.T) {
	m := &agent.Rival{P: agent.Presets["merchant"]}
	p := &agent.Rival{P: agent.Presets["pirate"]}
	b := &agent.Rival{P: agent.Presets["baron"]}
	pf, ps := gearSplit(p.P)
	bf, bs := gearSplit(b.P)
	switch {
	case exploreMoves(p) <= exploreMoves(m):
		t.Error("a pirate explores no further than a merchant")
	case pickWithin(p) <= pickWithin(m):
		t.Error("a pirate is as picky about pairs as a merchant")
	case gearSpend(p.P) <= gearSpend(m.P):
		t.Error("a pirate spends no more on gear than a merchant")
	case pf <= ps || bs <= bf:
		t.Errorf("gear splits: pirate %d:%d baron %d:%d", pf, ps, bf, bs)
	case shieldFloor(b.P) <= shieldFloor(m.P):
		t.Error("a baron keeps no more shields than a merchant")
	}
	e := &agent.Rival{P: agent.Presets["merchant"], Focus: agent.Explore}
	if exploreMoves(e) <= exploreMoves(m) || pairsWanted(e) <= pairsWanted(m) {
		t.Error("an explore day looks no further than a trade day")
	}
}
