package goals

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// In a game whose rivals don't cloak, a rich rival buys no cloak and
// never quits cloaked, even with one aboard; it parks to hide instead,
// reckless or not.
func TestNoCloaks(t *testing.T) {
	w := threatened(false)
	c := int64(6000000)
	w.Status.Credits = &c
	turns := 5
	w.Status.Turns = &turns
	w.Status.Gear = &events.Gear{}
	w.NoCloaks = true
	reckless := agent.Presets["reckless"]
	if got := cloaksToBuy(w, reckless, 1000000); got != 0 {
		t.Errorf("no cloaks: buys %d", got)
	}
	w.Status.Gear.Cloaks = 1
	if CloakTonight(w, reckless) {
		t.Error("no cloaks: cloaks with one aboard")
	}
	if !WantPark(&agent.Rival{W: w, P: reckless}) {
		t.Error("reckless with 6M aboard and no cloaks: should park to hide")
	}
	c = 3000000
	if WantPark(&agent.Rival{W: w, P: reckless}) {
		t.Error("reckless, 3M aboard, no threat: not rich enough to hide")
	}
}

// The Feds protect a ship with alignment 0 or more, under 1,000
// experience and 50 fighters or fewer; fedSpot finds the nearest
// FedSpace sector only for such a ship.
func TestFedSafe(t *testing.T) {
	fed := func(align, exp, fighters int) *world.World {
		w := world.New()
		w.Status.Alignment, w.Status.Experience, w.Status.Fighters = &align, &exp, &fighters
		w.Here = 30
		w.Sectors = map[int]*events.Sector{
			30: {SectorView: events.SectorView{Sector: 30}, Warps: []int{31}},
			31: {SectorView: events.SectorView{Sector: 31}, Warps: []int{30, 7}},
			7:  {SectorView: events.SectorView{Sector: 7}, Warps: []int{31}},
		}
		return w
	}
	for _, c := range []struct {
		align, exp, fighters int
		want                 bool
	}{
		{0, 999, 50, true},
		{-1, 0, 0, false},     // evil
		{100, 1000, 0, false}, // too experienced
		{100, 10, 51, false},  // too armed
	} {
		w := fed(c.align, c.exp, c.fighters)
		if got := FedSafe(w); got != c.want {
			t.Errorf("alignment %d, experience %d, %d fighters: FedSafe %v, want %v", c.align, c.exp, c.fighters, got, c.want)
		}
		s, n := fedSpot(w)
		if c.want && (s != 7 || n != 2) || !c.want && s != 0 {
			t.Errorf("alignment %d, experience %d, %d fighters: fedSpot %d in %d moves", c.align, c.exp, c.fighters, s, n)
		}
	}
	if FedSafe(world.New()) {
		t.Error("unknown status: not FedSafe")
	}
}
