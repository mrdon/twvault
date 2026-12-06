package world

import (
	"fmt"
	"testing"
	"time"
)

// Two days' rankings as the game lists them (the shape of day_kill's):
// a trader busting planets overnight (experience up, alignment down by
// 40 a bust) is a contender for the experience win; a steady trader
// below the bar is not.
func TestStandings(t *testing.T) {
	w := New()
	w.Status.Trader = "Hun Raider"
	w.Wins.Experience = 30000
	list := func(day int, buster, steady [2]int) {
		w.Date = time.Date(2038, 12, day, 9, 0, 0, 0, time.UTC)
		line := fmt.Sprintf(`{"type":"rankings","traders":[{"rank":1,"name":"Bo Buster","experience":%d,"alignment":%d,"ship":"StarMaster"},`+
			`{"rank":2,"name":"Hun Raider","experience":5000,"alignment":-100},{"rank":3,"name":"Sam Steady","experience":%d,"alignment":%d}]}`,
			buster[0], buster[1], steady[0], steady[1])
		w.Apply("rankings", []byte(line))
	}
	list(5, [2]int{9000, 300}, [2]int{6000, 200})
	if w.Contender("Bo Buster") || w.Busting("Bo Buster") {
		t.Error("one listing shows no trend, and 9,000 is far from 30,000")
	}
	list(6, [2]int{16500, -3700}, [2]int{6500, 210})
	if !w.Busting("Bo Buster") || w.Surge("Bo Buster") != 7500 {
		t.Errorf("busting %v surge %d", w.Busting("Bo Buster"), w.Surge("Bo Buster"))
	}
	if lead, exp := w.Leader(); lead != "Bo Buster" || exp != 16500 {
		t.Errorf("leader %s %d", lead, exp)
	}
	if got := w.Contenders(); len(got) != 1 || got[0] != "Bo Buster" {
		t.Errorf("contenders %v", got)
	}
	if _, ok := w.Standings["Hun Raider"]; ok {
		t.Error("the rival's own listing is not another trader's standing")
	}
	// The same day listed again keeps the earlier day as the trend.
	list(6, [2]int{16600, -3740}, [2]int{6500, 210})
	if s := w.Standings["Bo Buster"]; s.PrevExperience != 9000 {
		t.Errorf("prev %+v", s)
	}
}
