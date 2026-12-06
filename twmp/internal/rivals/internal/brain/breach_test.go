package brain

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// A merchant fights a stack only once it has paid there on
// knobs.K.TollFight days, and only when that many days of its tolls
// there cost more than the fighters it would lose. A hunter with an
// army also fights the area leader's thin stacks once that realm holds
// knobs.K.PirateLead percent of what it has seen, a few a day.
func TestStackWorthFighting(t *testing.T) {
	w := world.New()
	f := 1000
	w.Status.Fighters = &f
	r := &agent.Rival{W: w, P: agent.Presets["merchant"]}
	// 60 guards cost 60 fighters at 200 (odds 1 unknown ship): 12,000.
	w.Tolled = map[int]*world.TollLog{5: {Days: 2, Paid: 20000}}
	if stackWorthFighting(r, 5, 60, "Zed") {
		t.Error("fought after 2 days")
	}
	w.Tolled[5] = &world.TollLog{Days: 3, Paid: 9000} // 3,000 a day: 9,000 < 12,000
	if stackWorthFighting(r, 5, 60, "Zed") {
		t.Error("fought a stack whose 3 days of tolls cost less than fighting")
	}
	w.Tolled[5] = &world.TollLog{Days: 3, Paid: 15000} // 5,000 a day: 15,000 > 12,000
	if !stackWorthFighting(r, 5, 60, "Zed") {
		t.Error("paid a stack whose 3 days of tolls cost more than fighting")
	}
	p := &agent.Rival{W: w, P: agent.Presets["pirate"]}
	// Zed's stacks in 4 of the 10 sectors seen: 40%.
	w.Guards = map[int]world.Guard{}
	for s := 1; s <= 10; s++ {
		w.Sectors[s] = &events.Sector{SectorView: events.SectorView{Sector: s}}
		if s <= 4 {
			w.Guards[s] = world.Guard{Owner: "Zed", Count: 60, Mode: "toll"}
		}
	}
	w.Guards[5] = world.Guard{Owner: "Ann", Count: 60, Mode: "toll"}
	if stackWorthFighting(p, 9, 60, "Zed") {
		t.Error("a pirate with 1,000 fighters fought a stack it never paid")
	}
	f = 3000
	if !stackWorthFighting(p, 9, 60, "Zed") {
		t.Error("a pirate with 3,000 fighters paid the leader's stack")
	}
	if stackWorthFighting(p, 9, 60, "Ann") {
		t.Error("a pirate fought a stack of a realm not leading")
	}
	if stackWorthFighting(p, 9, 150, "Zed") {
		t.Error("a pirate fought a thick stack")
	}
	w.Fights.Stacks = 2
	if stackWorthFighting(p, 9, 60, "Zed") {
		t.Error("a pirate fought past its daily cap")
	}
	w.Fights.Stacks = 0
	delete(w.Guards, 4)
	delete(w.Guards, 3) // Zed's: 20%
	if stackWorthFighting(p, 9, 60, "Zed") {
		t.Error("a pirate fought a realm under the lead share")
	}
}
