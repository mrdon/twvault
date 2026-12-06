package goals

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// armingWorld is huntingWorld on a line of sectors: the pirate in
// 100, a class 0 port in 102, the thief in 400 at the far end.
func armingWorld(turns int) *world.World {
	w := huntingWorld()
	line := []int{100, 101, 102, 103, 104, 400}
	for i, s := range line {
		var ws []int
		if i > 0 {
			ws = append(ws, line[i-1])
		}
		if i+1 < len(line) {
			ws = append(ws, line[i+1])
		}
		w.Sectors[s] = &events.Sector{SectorView: events.SectorView{Sector: s}, Warps: ws}
	}
	w.Sectors[102].Port = &events.PortSummary{Name: "Shop", Class: 0}
	w.Here = 100
	w.Status.Turns = &turns
	return w
}

// A pirate with 2,500 fighters that finds the thief's StarMaster today
// goes to buy the 4,100 it needs and comes back, after any ship it
// can take now; not on a trip longer than its Boldness allows, nor
// one the turns left don't cover, nor without the credits.
func TestArmToday(t *testing.T) {
	w := armingWorld(200)
	r := &agent.Rival{W: w, P: pirate, Logf: t.Logf}
	got, arm := pickTarget(r, map[string]bool{}, "")
	if got == nil || got.Name != "Merchant" || arm != "Thief" {
		t.Fatalf("picked %+v, arm %q: want the merchant now, then arm for the thief", got, arm)
	}
	delete(w.Others, "Merchant")
	if got, arm := pickTarget(r, map[string]bool{}, ""); got != nil || arm != "Thief" {
		t.Fatalf("picked %+v, arm %q: want to arm for the thief", got, arm)
	}
	if trip, no := armTrip(w, pirate, thiefPrey(w)); no != "" || trip != 5 {
		t.Errorf("trip %d (%s), want 2 to the shop and 3 back", trip, no)
	}
	if ArmedFor(w, "Thief") {
		t.Error("armed for the thief with 2,500 fighters")
	}
	f := 4200
	w.Status.Fighters = &f
	if !ArmedFor(w, "Thief") {
		t.Error("not armed for the thief with 4,200 fighters")
	}
	if h := ReturnHunt(w, &Hunt{ArmFor: "Thief", Left: 3}); h.Only != "Thief" || h.Turns < 5 {
		t.Errorf("return hunt %+v, want only the thief, turns for the 5 moves there and the fight", h)
	}

	defer func(k knobs.Knobs) { knobs.K = k }(knobs.K)
	cases := []struct {
		name string
		set  func(w *world.World)
	}{
		{"a timid hunter", func(*world.World) { knobs.K.ArmTrip = 5 }}, // 5 × 9/10 < 5
		{"few turns left", func(w *world.World) { n := 25; w.Status.Turns = &n }},
		{"no credits", func(w *world.World) { c := int64(50000); w.Status.Credits = &c }},
		{"seen yesterday", func(w *world.World) { w.Others["Thief"].Date = "2026-12-03" }},
	}
	for _, c := range cases {
		knobs.K = knobs.Default
		w := armingWorld(200)
		c.set(w)
		if trip, no := armTrip(w, pirate, thiefPrey(w)); no == "" {
			t.Errorf("%s: arms on a %d-turn trip", c.name, trip)
		}
	}
}

func thiefPrey(w *world.World) world.Prey {
	for _, p := range w.Prey(knobs.K.ThreatDays) {
		if p.Name == "Thief" {
			return p
		}
	}
	return world.Prey{}
}
