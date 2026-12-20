package victory

import (
	"testing"

	"github.com/mrdon/twvault/internal/tw103d/census"
)

// A kill is credited along the timeline: the victim's times destroyed
// rise with KilledBy naming the killer; aliens and one's own doing
// credit nobody, and kills carry over.
func TestScoreKills(t *testing.T) {
	prev := []histTrader{{Index: 2, Name: "Zed", Kills: 1}, {Index: 3, Name: "Bob", BlownUp: 1}}
	now := []histTrader{{Index: 2, Name: "Zed"}, {Index: 3, Name: "Bob", BlownUp: 3, KilledBy: 2}}
	scoreTraders(now, prev)
	if now[0].Kills != 3 || now[0].Score.Parts["kills"] != 300 || now[1].Kills != 0 {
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

// Colonists on a trader's own planets score, 1 per 100,000; an empty
// planet scores nothing, and others' colonists aren't theirs.
func TestScoreColonists(t *testing.T) {
	c := &census.Census{Day: 10, Players: []census.Player{{Index: 2, Name: "Zed", BBSName: "Zed"}},
		Planets: []census.Planet{
			{Number: 3, Sector: 9, Owner: census.Owner{Player: 2}, Colonists: 1104},
			{Number: 4, Sector: 9, Owner: census.Owner{Player: 2}, Citadel: 1, Colonists: 600},
			{Number: 5, Sector: 9, Owner: census.Owner{Player: 2}},
			{Number: 6, Sector: 9, Owner: census.Owner{Player: 7}, Colonists: 5000},
		}}
	hist, _ := histOf(c, nil, nil)
	scoreTraders(hist, nil)
	if len(hist) != 1 || hist[0].Colonists != 1704 {
		t.Fatalf("history %+v", hist)
	}
	if p := hist[0].Score.Parts; p["colonists"] != 17 || p["citadels"] != 100 || hist[0].Score.Total != 117 {
		t.Errorf("score %+v", hist[0].Score)
	}
}

// A sector scores as held with ScoreFighters of the trader's own
// fighters: a lone decoy or a thin stack scores nothing.
func TestScoreSectors(t *testing.T) {
	zed := census.Owner{Player: 2}
	c := &census.Census{Day: 10, Players: []census.Player{{Index: 2, Name: "Zed", BBSName: "Zed"}},
		Fighters: []census.Fighters{
			{Sector: 10, Count: 1, Owner: zed},
			{Sector: 11, Count: ScoreFighters - 1, Owner: zed},
			{Sector: 12, Count: ScoreFighters, Owner: zed},
			{Sector: 13, Count: 900, Owner: zed},
		}}
	hist, _ := histOf(c, nil, nil)
	scoreTraders(hist, nil)
	if len(hist) != 1 || hist[0].Held != 4 || hist[0].Strong != 2 {
		t.Fatalf("history %+v", hist)
	}
	if p := hist[0].Score.Parts; p["sectors"] != 4 {
		t.Errorf("score %+v", hist[0].Score)
	}
}

// An alien ship destroyed is the ship's kill count rising beyond the
// traders' ships credited; a new ship counts from 0.
func TestScoreAliens(t *testing.T) {
	prev := []histTrader{{Index: 2, Name: "Zed", ShipKills: 3, Aliens: 1}, {Index: 3, Name: "Bob"}}
	now := []histTrader{{Index: 2, Name: "Zed", ShipKills: 7}, {Index: 3, Name: "Bob", BlownUp: 1, KilledBy: 2}}
	scoreTraders(now, prev)
	if now[0].Kills != 1 || now[0].Aliens != 4 || now[0].Score.Parts["aliens"] != 40 || now[0].Score.Parts["kills"] != 100 {
		t.Errorf("after 4 kills, one a trader: %+v %+v", now[0], now[0].Score)
	}
	again := []histTrader{{Index: 2, Name: "Zed", ShipKills: 2}, {Index: 3, Name: "Bob", BlownUp: 1}}
	scoreTraders(again, now)
	if again[0].Aliens != 6 {
		t.Errorf("a new ship with 2 kills: aliens %d, want 6", again[0].Aliens)
	}
}
