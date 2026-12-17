package victory

import "testing"

// A kill is credited along the timeline: the victim's times destroyed
// rise with KilledBy naming the killer; aliens and one's own doing
// credit nobody, and kills carry over.
func TestScoreKills(t *testing.T) {
	prev := []histTrader{{Index: 2, Name: "Zed", Kills: 1}, {Index: 3, Name: "Bob", BlownUp: 1}}
	now := []histTrader{{Index: 2, Name: "Zed"}, {Index: 3, Name: "Bob", BlownUp: 3, KilledBy: 2}}
	scoreTraders(now, prev)
	if now[0].Kills != 3 || now[0].Score.Parts["kills"] != 150 || now[1].Kills != 0 {
		t.Errorf("kills %+v", now)
	}
	self := []histTrader{{Index: 2, Name: "Zed", BlownUp: 1, KilledBy: 2}}
	scoreTraders(self, []histTrader{{Index: 2, Name: "Zed"}})
	if self[0].Kills != 0 {
		t.Errorf("self-destruction scored %+v", self)
	}
	// A new trader in an old record starts from nothing.
	reused := []histTrader{{Index: 2, Name: "Newcomer"}}
	scoreTraders(reused, []histTrader{{Index: 2, Name: "Zed", Kills: 4}})
	if reused[0].Kills != 0 {
		t.Errorf("reused record kept kills %+v", reused)
	}
}
