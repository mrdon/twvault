package goals

import (
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/events"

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
	// Builders and warlords have games of their own, and a pirate
	// busts only when it races for experience; a thief converts its
	// treasury as a merchant does.
	for _, p := range []string{"baron", "pirate", "warlord"} {
		if WantExperience(vetWorld(3_000, 3_000_000), agent.Presets[p]) {
			t.Errorf("a %s bought experience", p)
		}
	}
	if !WantExperience(vetWorld(3_000, 3_000_000), agent.Presets["thief"]) {
		t.Error("a thief didn't buy experience with 3.1M")
	}
	w = vetWorld(3_000, 3_000_000)
	w.Ambition = string(agent.MostExperience)
	if !WantExperience(w, agent.Presets["pirate"]) {
		t.Error("a pirate after experience didn't buy it with 3.1M")
	}
}

// A thief converts as the end presses or once robbed, never early for
// fear: a kill takes a tenth of its experience, while its treasury
// behind a citadel's fighters earns 4% a night.
func TestThiefConvertsLate(t *testing.T) {
	th := agent.Presets["thief"]
	at := func(day int, treasury int64) *world.World {
		w := vetWorld(5_000, treasury)
		align := -1_200
		w.Status.Alignment = &align
		w.Killers = map[string]string{"Grim Reaver": w.Date.Format(time.DateOnly)}
		w.Wins = world.Wins{Experience: 26_000, Days: 30, Began: w.Date.AddDate(0, 0, 1-day)}
		return w
	}
	if w := at(15, 4_000_000); WantExperience(w, th) {
		t.Error("day 15, 4M, a hunter about: a thief converted early")
	}
	w := at(15, 4_000_000)
	w.Estate.Planets[0].Robbed = w.Date.Format(time.DateOnly)
	if !WantExperience(w, th) {
		t.Error("day 15, 4M, robbed: a thief didn't convert")
	}
	if w := at(29, 4_000_000); !WantExperience(w, th) {
		t.Error("day 29, 4M: a thief didn't convert at the end")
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

// With money off a merchant starts once its riches, and the interest
// the rest of its treasury earns while it busts, cover the gap: the
// soonest it can win. Short of that, it waits for expDue.
func TestExpSoon(t *testing.T) {
	m := agent.Presets["merchant"]
	at := func(treasury int64) *world.World {
		w := vetWorld(6_800, treasury)
		w.Wins = world.Wins{Experience: 26_000, Days: 30, Began: w.Date.AddDate(0, 0, -25)}
		return w
	}
	// 19,200 to buy: 10.6M with the spare, three days at 9,000 a day.
	if w := at(10_200_000); expDue(w) || !expSoon(w) || !WantExperience(w, m) {
		t.Errorf("10.2M on day 26: due %v, soon %v; want soon", expDue(w), expSoon(w))
	}
	if w := at(9_500_000); expSoon(w) || WantExperience(w, m) {
		t.Errorf("9.5M on day 26: soon %v; want to wait", expSoon(w))
	}
}

// Past the target a racer that knows of a hunter buys a kill's worth
// more (26,000 needs 28,900) with what is left, and stops there; with
// no hunter about, the target is enough.
func TestExpAim(t *testing.T) {
	m := agent.Presets["merchant"]
	hunter := func(w *world.World) {
		w.Killers = map[string]string{"Grim Reaver": w.Date.Format(time.DateOnly)}
	}
	w := vetWorld(26_000, 1_000_000)
	w.Wins = world.Wins{Experience: 26_000}
	if ExpRace(w, m) || WantExperience(w, m) {
		t.Error("bought past the target with no hunter about")
	}
	hunter(w)
	if got := expAim(w, m); got < 28_889 || got > 29_000 {
		t.Errorf("aim %d, want just past 28,889", got)
	}
	if !ExpRace(w, m) || !WantExperience(w, m) {
		t.Error("didn't buy the kill buffer at the target with 1M")
	}
	if g := BuyExperience(w, m, false); g == nil {
		t.Error("buffer: nothing to do, want a draw or a trip")
	}
	w = vetWorld(26_000, 0)
	w.Wins = world.Wins{Experience: 26_000}
	hunter(w)
	credits := int64(20_000)
	w.Status.Credits, w.Bank = &credits, 0
	if WantExperience(w, m) {
		t.Error("bought the buffer without a trip's worth")
	}
	x := expAim(w, m)
	w.Status.Experience = &x
	if ExpRace(w, m) {
		t.Error("still racing at the aim")
	}
}

// With money on, a trader races for whichever win falls sooner: the
// gap's price, plus the days of busting it and the hold, against the
// money target.
func TestExpRaceDays(t *testing.T) {
	m := agent.Presets["merchant"]
	at := func(x int, treasury int64) *world.World {
		w := vetWorld(x, treasury)
		w.Wins = world.Wins{Money: 12_000_000, Experience: 26_000}
		w.TurnWorth = 900
		return w
	}
	// 19,000 short: 10.4M and three days of busting, against 12M
	// about four days of interest and trading away.
	if w := at(7_000, 10_000_000); ExpRace(w, m) {
		t.Errorf("raced for experience: %d days to its price, %d to the money", richDays(w, buyCost(w)), richDays(w, w.Wins.Money))
	}
	// 4,000 short: 2.2M, already in hand.
	if w := at(22_000, 10_000_000); !ExpRace(w, m) {
		t.Error("raced for money with the experience in hand")
	}
}

// A racer's credits are experience: none go on gear beyond holds and
// the shield floor.
func TestExpRaceNoGear(t *testing.T) {
	m := agent.Presets["merchant"]
	w := vetWorld(6_000, 9_000_000)
	w.Wins = world.Wins{Experience: 26_000}
	credits, fighters, shields := int64(3_000_000), 0, 500
	w.Status.Credits, w.Status.Fighters, w.Status.Shields = &credits, &fighters, &shields
	w.Bank, w.NoShipyards = 500_000, true // its best ship, and the bank full
	if got := Shopping(w, m); got["fighters"] > 0 || got["shields"] > 0 {
		t.Errorf("racing: bought %v", got)
	}
	w.Wins.Experience = 0
	if got := Shopping(w, m); got["fighters"] == 0 {
		t.Errorf("not racing: bought %v, want fighters", got)
	}
}

// A racer converts its riches early once it knows of a hunter and has
// ExpThreat, or as they come once a treasury of its was emptied.
func TestExpThreat(t *testing.T) {
	m := agent.Presets["merchant"]
	at := func(treasury int64) *world.World {
		w := vetWorld(5_000, treasury)
		w.Wins = world.Wins{Experience: 26_000, Days: 30, Began: w.Date.AddDate(0, 0, -14)}
		return w
	}
	if w := at(4_000_000); WantExperience(w, m) {
		t.Error("day 15, 4M, no hunter: bought")
	}
	w := at(4_000_000)
	w.Killers = map[string]string{"Grim Reaver": w.Date.Format(time.DateOnly)}
	if !WantExperience(w, m) {
		t.Error("day 15, 4M, a hunter about: didn't convert")
	}
	w = at(400_000)
	if WantExperience(w, m) {
		t.Error("day 15, 0.4M: bought")
	}
	w.Estate.Planets[0].Robbed = w.Date.Format(time.DateOnly)
	if !WantExperience(w, m) {
		t.Error("day 15, 0.4M, robbed: didn't convert")
	}
}
