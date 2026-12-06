package goals

import (
	"testing"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

func richWorld(credits int64, align int) *world.World {
	w := world.New()
	w.Status.Credits, w.Status.Alignment = &credits, &align
	return w
}

// Every persona vaults once rich; a careful one far sooner, a reckless
// one later, and an untaxed rival that fears no hunter later still.
func TestVaultAt(t *testing.T) {
	w := richWorld(0, 100)
	at := func(name string) int64 { return vaultAt(w, agent.Presets[name]) }
	k := int64(knobs.K.VaultAt)
	if at("merchant") != k {
		t.Errorf("merchant: %d, want the knob", at("merchant"))
	}
	if c, r := at("careful"), at("reckless"); c >= k/3 || r <= k {
		t.Errorf("careful %d, reckless %d", c, r)
	}
	pirate := at("pirate")
	*w.Status.Alignment = -50
	if at("pirate") != 2*pirate {
		t.Errorf("an untaxed, unhunted pirate: %d, want %d", at("pirate"), 2*pirate)
	}
	if at("thief") > k {
		t.Errorf("an evil thief is always hunted: %d", at("thief"))
	}
	for _, name := range []string{"merchant", "pirate", "thief", "reckless"} {
		p := agent.Presets[name]
		if Vaults(richWorld(100_000, 100), p) || !Vaults(richWorld(3*k, 100), p) {
			t.Errorf("%s: vaults poor or not rich", name)
		}
	}
	if !Vaults(richWorld(0, 0), agent.Presets["baron"]) {
		t.Error("a baron builds from the start")
	}
}

// A non-builder builds its citadel to level 2 and no further; a baron
// goes on.
func TestTopLevel(t *testing.T) {
	w := world.New()
	w.Estate.Planets = []*world.Planet{{Number: 3, Citadel: 2, Colonists: [3]int{1000, 500, 600}, Amount: [3]int{900, 900, 900}}}
	if WantCitadel(w, agent.Presets["merchant"]) != nil {
		t.Error("a merchant stops at level 2")
	}
	if WantCitadel(w, agent.Presets["baron"]) == nil {
		t.Error("a baron builds level 3")
	}
	if g := colonistGoal(w, agent.Presets["pirate"], world.Planet{}); g != 550 {
		t.Errorf("pirate colonist goal for level 1: %d", g)
	}
	if g := colonistGoal(w, agent.Presets["pirate"], world.Planet{Citadel: 2}); g != 1100 {
		t.Errorf("pirate colonist goal at level 2: %d", g)
	}
	if VaultTurns(agent.Presets["baron"]) != 0 || VaultTurns(agent.Presets["merchant"]) >= knobs.K.VaultTurns {
		t.Error("turn caps: none for a baron, under the knob for a Build-2 merchant")
	}
}

// A hunter keeps a float aboard for same-day arming; a merchant only
// working capital.
func TestKeepAboard(t *testing.T) {
	defer func(k knobs.Knobs) { knobs.K = k }(knobs.K)
	knobs.K.TreasuryCap = 0
	w := richWorld(2_000_000, 0)
	m, p := toStash(w, agent.Presets["merchant"]), toStash(w, agent.Presets["pirate"])
	if m-p != int64(knobs.K.HuntFloat) {
		t.Errorf("merchant stashes %d, pirate %d: want the pirate to keep HuntFloat more", m, p)
	}
}

// A hunter jettisons to stay below 0 alignment; a merchant, a thief
// (its own path) and a baron (it wants the commission) don't.
func TestOutlaw(t *testing.T) {
	w := richWorld(60_000, 5)
	turns := 200
	w.Status.Turns = &turns
	if !WantOutlaw(w, agent.Presets["pirate"]) || !WantOutlaw(w, agent.Presets["raider"]) {
		t.Error("a good hunter should go below 0")
	}
	for _, name := range []string{"merchant", "thief", "baron"} {
		if WantOutlaw(w, agent.Presets[name]) {
			t.Errorf("%s turned outlaw", name)
		}
	}
	*w.Status.Alignment = -20
	if WantOutlaw(w, agent.Presets["pirate"]) {
		t.Error("already below the line")
	}
}

// An outlaw too good for one jettison busts planets down to its line;
// a merchant never does.
func TestOutlawBust(t *testing.T) {
	w := richWorld(1_000_000, 200)
	holds := 70
	w.Status.Holds = &holds
	if n := bustLoops(w, agent.Presets["pirate"]); n != 4 { // 200+10-70 = 140: 4 at 40
		t.Errorf("pirate at 200: %d busts", n)
	}
	*w.Status.Alignment = 50
	if n := bustLoops(w, agent.Presets["pirate"]); n != 0 {
		t.Errorf("pirate at 50: %d busts, want the jettison alone", n)
	}
	if WantPlanetBust(w, agent.Presets["merchant"]) {
		t.Error("a merchant busted planets")
	}
}
