package brain

import (
	"testing"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// A merchant fights a stack only once it has paid there on
// knobs.K.TollFight days, and only when that many days of its tolls
// there cost more than the fighters it would lose; a hunter with an
// army fights every stack.
func TestStackWorthFighting(t *testing.T) {
	w := world.New()
	f := 1000
	w.Status.Fighters = &f
	r := &agent.Rival{W: w, P: agent.Presets["merchant"]}
	// 60 guards cost 60 fighters at 200 (odds 1 unknown ship): 12,000.
	w.Tolled = map[int]*world.TollLog{5: {Days: 2, Paid: 20000}}
	if stackWorthFighting(r, 5, 60) {
		t.Error("fought after 2 days")
	}
	w.Tolled[5] = &world.TollLog{Days: 3, Paid: 9000} // 3,000 a day: 9,000 < 12,000
	if stackWorthFighting(r, 5, 60) {
		t.Error("fought a stack whose 3 days of tolls cost less than fighting")
	}
	w.Tolled[5] = &world.TollLog{Days: 3, Paid: 15000} // 5,000 a day: 15,000 > 12,000
	if !stackWorthFighting(r, 5, 60) {
		t.Error("paid a stack whose 3 days of tolls cost more than fighting")
	}
	p := &agent.Rival{W: w, P: agent.Presets["pirate"]}
	if stackWorthFighting(p, 9, 60) {
		t.Error("a pirate with 1,000 fighters fought a stack it never paid")
	}
	f = 3000
	if !stackWorthFighting(p, 9, 60) {
		t.Error("a pirate with 3,000 fighters paid")
	}
}
