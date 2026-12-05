package agent

import (
	"math/rand/v2"
	"testing"
)

// Caution() gives each old preset the Caution it had as a field, so
// code written against the field ports by adding "()".
func TestCautionMatchesOldPresets(t *testing.T) {
	for name, want := range map[string]int{"merchant": 4, "careful": 9, "reckless": 0, "raider": 3, "pirate": 2} {
		if got := Presets[name].Caution(); got != want {
			t.Errorf("%s: Caution() %d, want %d", name, got, want)
		}
	}
}

// Jitter draws Trade and Raid first, as the old three-trait Jitter did,
// so a rival's Trade, Raid and Hunts() are what they were.
func TestJitterKeepsTradeAndRaid(t *testing.T) {
	for seed := range uint64(200) {
		p := Presets["raider"]
		old := rand.New(rand.NewPCG(seed, 9))
		j := func(v int) int { return min(10, max(0, v+old.IntN(3)-1)) }
		trade, raid := j(p.Trade), j(p.Raid)
		got := p.Jitter(rand.New(rand.NewPCG(seed, 9)))
		if got.Trade != trade || got.Raid != raid {
			t.Fatalf("seed %d: trade %d raid %d, want %d %d", seed, got.Trade, got.Raid, trade, raid)
		}
		if got.Trait == "" || got.Ambition == "" {
			t.Fatalf("seed %d: no trait or ambition drawn: %+v", seed, got)
		}
	}
}

// Presets' traits and ambitions follow their flavors: pirates lean to
// raiding wins and spoiling, barons to planets and turtling.
func TestPresetsDrawInCharacter(t *testing.T) {
	count := func(preset string) (map[Trait]int, map[Ambition]int) {
		ts, as := map[Trait]int{}, map[Ambition]int{}
		for seed := range uint64(500) {
			p := Presets[preset].Jitter(rand.New(rand.NewPCG(seed, 1)))
			ts[p.Trait]++
			as[p.Ambition]++
		}
		return ts, as
	}
	mt, ma := count("merchant")
	pt, pa := count("pirate")
	bt, ba := count("baron")
	t.Logf("merchant %v %v\npirate %v %v\nbaron %v %v", mt, ma, pt, pa, bt, ba)
	if ma[MostMoney] < ma[Capitals] || pa[Capitals] < pa[MostMoney] || ba[PlanetBases] < ba[MostMoney] {
		t.Error("ambitions out of character")
	}
	if pt[Spoiler] <= mt[Spoiler] || bt[Turtle] <= pt[Turtle] {
		t.Error("traits out of character")
	}
}

// Pick takes only the best few, never one under half the best, never
// one that is off, and is the same for the same source.
func TestPick(t *testing.T) {
	opts := []Option{{Name: "a", Score: 100}, {Name: "b", Score: 60}, {Name: "c", Score: 49},
		{Name: "d", Score: 500, Off: true}, {Name: "e", Score: 0}}
	seen := map[string]int{}
	for seed := range uint64(300) {
		o := Pick(opts, rand.New(rand.NewPCG(seed, 2)))
		if o2 := Pick(opts, rand.New(rand.NewPCG(seed, 2))); o2.Name != o.Name {
			t.Fatalf("seed %d: %s then %s", seed, o.Name, o2.Name)
		}
		seen[o.Name]++
	}
	if seen["c"]+seen["d"]+seen["e"] > 0 || seen["a"] <= seen["b"] || seen["b"] == 0 {
		t.Errorf("picks %v", seen)
	}
	if o := Pick([]Option{{Name: "x", Off: true, Score: 5}}, rand.New(rand.NewPCG(1, 1))); o.Name != "" {
		t.Errorf("picked %q from none available", o.Name)
	}
}
