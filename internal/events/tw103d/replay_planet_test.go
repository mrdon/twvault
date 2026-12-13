package tw103d

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// The planet action replayed on sessions a person played.
func TestReplayPlanet(t *testing.T) {
	d := replay(t, "103d_planet_cargo.jsonl", 12, "planet", `{"take":{"fuel_ore":10}}`)
	if !d.OK || len(d.Moved) != 1 || d.Moved[0] != (events.MoveResult{Product: "fuel_ore", Side: "take", Count: 10}) {
		t.Errorf("take: %+v", d)
	}
	d = replay(t, "103d_planet_cargo.jsonl", 17, "planet", `{"leave":{"fuel_ore":5}}`)
	if !d.OK || len(d.Moved) != 1 || d.Moved[0].Side != "leave" || d.Moved[0].Count != 5 {
		t.Errorf("leave: %+v", d)
	}
	// Fighters: the choice, then Enter.
	d = replay(t, "103d_hardware_planet.jsonl", 56, "planet", `{"leave":{"fighters":500}}`)
	if !d.OK || len(d.Moved) != 1 || d.Moved[0].Product != "fighters" || d.Moved[0].Count != 500 {
		t.Errorf("leave fighters: %+v", d)
	}
}

// Terra's colonists: "max" takes the default, the empty holds, and the
// game lifts off.
func TestReplayTerra(t *testing.T) {
	d := replay(t, "103d_terra.jsonl", 7, "planet", `{"take":{"colonists":"max"}}`)
	if !d.OK || len(d.Moved) != 1 || d.Moved[0].Count != 20 {
		t.Errorf("Terra: %+v", d)
	}
}

// Terra with every hold full (a test trader's cargo of fuel ore): the
// game offers [0] groups, and Enter lifts off with none aboard. The
// action is refused at the command prompt, where a liftoff cannot start.
func TestReplayTerraNoHolds(t *testing.T) {
	d := replay(t, "103d_terra_no_holds.jsonl", 40, "planet", `{"take":{"colonists":1}}`)
	if d.OK || d.Reason != events.ReasonRefused || len(d.Moved) != 0 {
		t.Errorf("Terra: %+v", d)
	}
	acts := newActions()
	for _, tr := range capture(t, "103d_terra_no_holds.jsonl") {
		acts.Turn(tr, nil)
	}
	act, err := acts.New("liftoff", []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if k := acts.st.prompt.Kind; contains(act.Start(), k) {
		t.Errorf("liftoff can start at the %s prompt Terra left", k)
	}
}

// Terra drained by other traders (a TW Kelvin rival's day): 21 ready,
// but the default is the 69 empty holds, which moves none ("There
// aren't that many on Terra!"). "max" takes the 21.
func TestReplayTerraShort(t *testing.T) {
	d := replay(t, "103d_terra_short.jsonl", 37, "planet", `{"take":{"colonists":"max"}}`)
	if !d.OK || len(d.Moved) != 1 || d.Moved[0].Count != 21 {
		t.Errorf("Terra: %+v", d)
	}
}

// Terra with none ready: refused, saying why.
func TestReplayTerraEmpty(t *testing.T) {
	d := replay(t, "103d_terra_empty.jsonl", 264, "planet", `{"take":{"colonists":"max"}}`)
	if d.OK || d.Reason != events.ReasonRefused || d.Error != "Terra has no colonists ready to leave" {
		t.Errorf("Terra: %+v", d)
	}
}

// A planet made with a Genesis torpedo: the game asks which planet to
// land on though it lists one; colonists left to work fuel ore, and
// fighters, then the fighters taken back ("max": all ten).
func TestReplayColonists(t *testing.T) {
	d := replay(t, "103d_planet_colonists.jsonl", 5, "land", `{}`)
	if !d.OK || d.Planet == nil || *d.Planet != 3 {
		t.Errorf("land: %+v", d)
	}
	d = replay(t, "103d_planet_colonists.jsonl", 7, "planet",
		`{"leave":{"colonists":{"fuel_ore":"all"},"fighters":10}}`)
	want := []events.MoveResult{{Product: "colonists", Side: "leave", Count: 30, Group: "fuel_ore"},
		{Product: "fighters", Side: "leave", Count: 10}}
	if !d.OK || len(d.Moved) != 2 || d.Moved[0] != want[0] || d.Moved[1] != want[1] {
		t.Errorf("leave: %+v", d)
	}
	d = replay(t, "103d_planet_colonists.jsonl", 22, "planet", `{"take":{"fighters":"max"}}`)
	if !d.OK || len(d.Moved) != 1 || d.Moved[0].Count != 10 {
		t.Errorf("take fighters: %+v", d)
	}
	// The next session: some colonists back aboard, left to work
	// organics instead; then off the planet with L.
	d = replay(t, "103d_colonize.jsonl", 7, "planet", `{"take":{"colonists":{"fuel_ore":5}}}`)
	if !d.OK || len(d.Moved) != 1 || d.Moved[0].Count != 5 {
		t.Errorf("take colonists: %+v", d)
	}
	d = replay(t, "103d_colonize.jsonl", 17, "planet", `{"leave":{"colonists":{"organics":"all"}}}`)
	if !d.OK || len(d.Moved) != 1 || d.Moved[0].Group != "organics" {
		t.Errorf("leave colonists: %+v", d)
	}
	d = replay(t, "103d_colonize.jsonl", 22, "liftoff", `{}`)
	if !d.OK || *d.Sector != 342 {
		t.Errorf("liftoff: %+v", d)
	}
}

// Claiming the planet of a trader just destroyed.
func TestReplayClaim(t *testing.T) {
	if d := replay(t, "103d_capture_steal.jsonl", 10, "claim", `{}`); !d.OK {
		t.Errorf("claim: %+v", d)
	}
}

// A Genesis torpedo, and the planet named.
func TestReplayGenesis(t *testing.T) {
	d := replay(t, "103d_hardware_planet.jsonl", 50, "genesis", `{"name":"Home"}`)
	if !d.OK || d.Sector == nil || *d.Sector != 1000 {
		t.Errorf("genesis: %+v", d)
	}
}

// Genesis with none aboard, then at the StarDock and in deep space.
func TestReplayGenesisLive(t *testing.T) {
	d := replay(t, "103d_genesis.jsonl", 5, "genesis", `{"name":"Nowhere"}`)
	if d.OK || d.Reason != "refused" || d.Error != "You don't have any Genesis Torpedoes to launch!" {
		t.Errorf("no torpedoes: %+v", d)
	}
	d = replay(t, "103d_genesis.jsonl", 17, "genesis", `{"name":"Dockside"}`)
	if !d.OK || *d.Sector != 569 {
		t.Errorf("StarDock: %+v", d)
	}
	d = replay(t, "103d_genesis.jsonl", 23, "genesis", `{"name":"Second Home"}`)
	if !d.OK || *d.Sector != 342 {
		t.Errorf("342: %+v", d)
	}
}
