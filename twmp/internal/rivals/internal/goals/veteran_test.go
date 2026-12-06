package goals

import (
	"github.com/mrdon/twvault/internal/events"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// vetWorld is shopWorld's merchant with experience x, a treasury of
// treasury on a level 2 planet, a day's turns, and the default targets.
func vetWorld(x int, treasury int64) *world.World {
	w := shopWorld()
	turns, align := 300, 300
	w.Status.Experience, w.Status.Turns, w.Status.Alignment = &x, &turns, &align
	w.Estate.Planets = []*world.Planet{{Number: 3, Sector: 9, Name: "Oro", Citadel: 2, Treasury: treasury}}
	w.Wins = world.Wins{Money: 12_000_000, Experience: 8_000}
	return w
}

// A merchant buys the experience gap once its riches cover it; until
// then, and in a game without the experience win, it only trades.
func TestWantExperience(t *testing.T) {
	m := agent.Presets["merchant"]
	// 5,000 short: about 2.75M at 549 a point with the spare.
	if w := vetWorld(3_000, 2_000_000); WantExperience(w, m) {
		t.Error("bought 5,000 experience with 2.1M")
	}
	w := vetWorld(3_000, 3_000_000)
	if !ExpRace(w, m) || !WantExperience(w, m) {
		t.Error("didn't buy 5,000 experience with 3.1M")
	}
	if g, ok := BuyExperience(w, m, false).(*Stash); !ok || g.Draw <= 0 {
		t.Errorf("with 130,000 aboard and banked: %#v, want a draw on the treasury", BuyExperience(w, m, false))
	}
	credits := int64(3_000_000)
	w.Status.Credits = &credits
	if g, ok := BuyExperience(w, m, true).(*PlanetBust); !ok || g.loops != 2 {
		t.Errorf("with the money aboard: %#v, want a trip of 2 busts (a Freighter's torpedoes)", BuyExperience(w, m, true))
	}
	w.Wins.Experience = 0
	if ExpRace(w, m) || WantExperience(w, m) {
		t.Error("bought experience in a game without the experience win")
	}
	// Money off (new games' default): the experience race is the only
	// trader's race, however dear.
	w = vetWorld(3_000, 3_000_000)
	w.Wins.Money = 0
	if !ExpRace(w, m) || !WantExperience(w, m) {
		t.Error("didn't race experience with money off")
	}
	w.Wins.Experience = 30_000
	if !ExpRace(w, m) || WantExperience(w, m) {
		t.Error("with money off: no race for 27,000, or bought it with 3.1M")
	}
	// The money win is nearer when the gap costs more than it.
	w = vetWorld(3_000, 3_000_000)
	w.Wins.Money = 2_000_000
	if ExpRace(w, m) {
		t.Error("raced for experience costing 2.75M against a 2M money target")
	}
	// Builders, hunters and thieves have games of their own.
	for _, p := range []string{"baron", "pirate", "thief", "warlord"} {
		if WantExperience(vetWorld(3_000, 3_000_000), agent.Presets[p]) {
			t.Errorf("a %s bought experience", p)
		}
	}
}

// For a day of busts a ship is worth its torpedoes a trip as much as
// its moves: a StarMaster's 5 beat a Freighter's 2 by enough to change
// ships, a T'Khasi Orion's 1 is worth half a Freighter.
func TestBustScore(t *testing.T) {
	freighter := events.ShipSpec{MaxGenesis: 2, MovesPerDay: 375}
	starMaster := events.ShipSpec{MaxGenesis: 5, MovesPerDay: 333}
	orion := events.ShipSpec{MaxGenesis: 1, MovesPerDay: 333}
	f, s, o := bustScore(freighter), bustScore(starMaster), bustScore(orion)
	if s*10 <= f*13 || o*2 > f {
		t.Errorf("Freighter %d, StarMaster %d, Orion %d", f, s, o)
	}
}

// With money off a merchant can't wait for the whole price: busting is
// limited by turns, so it starts once waiting a day would leave too few
// days to bust the gap in, buying with what it has; it never draws more
// than today's turns can bust.
func TestExpDue(t *testing.T) {
	m := agent.Presets["merchant"]
	at := func(day int) *world.World {
		w := vetWorld(8_000, 10_000_000)
		w.Wins = world.Wins{Experience: 30_000, Days: 30, Began: w.Date.AddDate(0, 0, 1-day)}
		return w
	}
	if w := at(25); expDue(w) || WantExperience(w, m) {
		t.Errorf("day 25: due %v, bought 22,000 experience with 10M (%d a day)", expDue(w), bustDay(w))
	}
	w := at(28)
	if !expDue(w) || !WantExperience(w, m) {
		t.Errorf("day 28: due %v; didn't buy with 10M of the 12M price (%d a day)", expDue(w), bustDay(w))
	}
	g, ok := BuyExperience(w, m, false).(*Stash)
	if !ok || g.Draw > int64(300*10/bustTurns10)*bustCost(w)+working(w) {
		t.Errorf("drew %#v, more than a day's busts", BuyExperience(w, m, false))
	}
}
