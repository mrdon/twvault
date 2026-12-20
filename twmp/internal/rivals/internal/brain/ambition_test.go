package brain

import (
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// The 30-day targets (victory.Suggested), money switched on, as a rival
// knows them.
var season = world.Wins{Money: 12_000_000, Experience: 30_000, Bases: 3, BaseLevel: 2, Area: 65, AreaFighters: 50,
	Sectors: 1000, Days: 30, Began: day1}

// A baron that drew area of control on day one draws again among the
// wins it can work: in seasons such barons built realms out of the
// warlord's sectors. A stubborn one too, and one that remembers area
// from before.
func TestAmbitionFits(t *testing.T) {
	var log []string
	w := dayWorld(t, day1)
	r := rival(t, "baron", "Krell Ashfang", 7, w, &log)
	r.P.Ambition, r.P.Trait = agent.AreaOfControl, agent.Stubborn
	w.Wins = season
	Reconsider(r)
	if w.Ambition != "bases" {
		t.Fatalf("day one: %q, want bases\n%s", w.Ambition, strings.Join(log, "\n"))
	}
	w.Ambition, w.AmbitionDate = "area", day1.Format(time.DateOnly)
	w.Date = day1.AddDate(0, 0, 1)
	Reconsider(r)
	if w.Ambition != "bases" {
		t.Errorf("remembered area: kept %s", w.Ambition)
	}
	// Without the game's wins too.
	w.Ambition, w.AmbitionDate = "area", day1.Format(time.DateOnly)
	w.Wins = world.Wins{}
	Reconsider(r)
	if w.Ambition != "bases" {
		t.Errorf("no targets: kept %s", w.Ambition)
	}
	// A thief never reaches for area or bases, whatever it drew.
	for _, seed := range []uint64{7, 11, 13, 17, 19} {
		for _, a := range []agent.Ambition{agent.AreaOfControl, agent.PlanetBases} {
			w := dayWorld(t, day1)
			th := rival(t, "thief", "Odo Brack", seed, w, &log)
			th.P.Ambition, th.P.Trait = a, agent.Stubborn
			w.Wins = season
			Reconsider(th)
			if w.Ambition == "area" || w.Ambition == "bases" {
				t.Errorf("thief, seed %d, drew %s: %s", seed, a, w.Ambition)
			}
		}
	}
}

// The ambition follows progress among the wins a rival can work.
func TestAmbitionFollowsProgress(t *testing.T) {
	var log []string
	w := dayWorld(t, day1)
	// Close calls hold: a warlord's area (13 with its fighters) against
	// experience (12) at the same pace.
	wl := rival(t, "warlord", "Varn Hauler", 7, w, &log)
	w.Ambition, w.AmbitionDate = "area", day1.Format(time.DateOnly)
	w.Wins = world.Wins{}
	Reconsider(wl)
	if w.Ambition != "area" {
		t.Errorf("warlord: changed to %s", w.Ambition)
	}
	// Far behind on its realm, it still doesn't become "just a trader".
	w.AmbitionDate = day1.Format(time.DateOnly)
	w.Date = day1.AddDate(0, 0, 15)
	w.Wins = season
	Reconsider(wl)
	if w.Ambition == "none" {
		t.Errorf("warlord behind on area: gave up for none")
	}
	t.Log(strings.Join(log, "\n"))
}

// A rival on pace for the win it has keeps it: a merchant making
// money as fast as the target asks doesn't drift to experience.
func TestAmbitionKeptOnPace(t *testing.T) {
	var log []string
	w := dayWorld(t, day1)
	r := rival(t, "merchant", "Madame Oro", 7, w, &log)
	r.P.Ambition, r.P.Trait = agent.MostMoney, agent.Opportunist
	w.Wins = season
	Reconsider(r)
	w.Date = day1.AddDate(0, 0, 13)
	w.Bank = 3_000_000
	exp := 3000
	w.Status.Experience = &exp
	w.Wins = season
	Reconsider(r)
	if w.Ambition != "money" {
		t.Errorf("on pace for money: changed to %s\n%s", w.Ambition, strings.Join(log, "\n"))
	}
}

// Capitals isn't a win yet: a pirate that draws it on day one draws
// again among the wins the game has.
func TestAmbitionOffWinRedrawn(t *testing.T) {
	var log []string
	w := dayWorld(t, day1)
	r := rival(t, "pirate", "Tess Quillon", 7, w, &log)
	r.P.Ambition = agent.Capitals
	w.Wins = season
	Reconsider(r)
	if w.Ambition == "capitals" || w.Ambition == "" {
		t.Errorf("day one: %q, want a win the game has\n%s", w.Ambition, strings.Join(log, "\n"))
	}
}

// "Just a trader" is drawn again in a game with wins, on day one and
// when remembered; without wins it stays.
func TestAmbitionNoneRedrawn(t *testing.T) {
	for _, preset := range []string{"thief", "merchant"} {
		var log []string
		w := dayWorld(t, day1)
		r := rival(t, preset, "Odo Brack", 7, w, &log)
		r.P.Ambition = agent.NoAmbition
		w.Wins = season
		Reconsider(r)
		if w.Ambition == "none" || w.Ambition == "" {
			t.Errorf("%s, day one: %q, want a win\n%s", preset, w.Ambition, strings.Join(log, "\n"))
		}
		w = dayWorld(t, day1.AddDate(0, 0, 3))
		r = rival(t, preset, "Odo Brack", 7, w, &log)
		w.Wins = season
		w.Ambition, w.AmbitionDate = "none", day1.Format(time.DateOnly)
		Reconsider(r)
		if w.Ambition == "none" {
			t.Errorf("%s, remembered none on day 4: kept\n%s", preset, strings.Join(log, "\n"))
		}
	}
	var log []string
	w := dayWorld(t, day1)
	r := rival(t, "thief", "Odo Brack", 7, w, &log)
	r.P.Ambition = agent.NoAmbition
	Reconsider(r)
	if w.Ambition != "none" {
		t.Errorf("no wins: %q, want none kept", w.Ambition)
	}
}

// Money starts off in new games: a merchant that drew it races
// experience instead, and buys it (goals/veteran.go).
func TestMerchantWithoutMoney(t *testing.T) {
	var log []string
	w := dayWorld(t, day1)
	r := rival(t, "merchant", "Madame Oro", 7, w, &log)
	r.P.Ambition, r.P.Trait = agent.MostMoney, agent.Opportunist
	noMoney := season
	noMoney.Money = 0
	w.Wins = noMoney
	Reconsider(r)
	if w.Ambition != "experience" {
		t.Errorf("money off: %q, want experience\n%s", w.Ambition, strings.Join(log, "\n"))
	}
}

// A warlord far behind the experience leader late in the game turns
// spoiler for the day, so the leader's hunters take it up; a merchant
// in the same place doesn't, nor the warlord early on or close behind.
func TestSpoiler(t *testing.T) {
	var log []string
	at := func(preset string, day, leaderExp int) *agent.Rival {
		w := dayWorld(t, day1.AddDate(0, 0, day-1))
		w.Wins = season
		w.Ambition, w.AmbitionDate = "area", w.Date.Format(time.DateOnly)
		if preset == "merchant" {
			w.Ambition = "experience"
		}
		w.Standings = map[string]*world.Standing{"Madame Oro": {Experience: leaderExp, Alignment: 100,
			Date: w.Date.Format(time.DateOnly)}}
		r := rival(t, preset, "Varn Hauler", 7, w, &log)
		r.P.Trait = agent.Stubborn
		Reconsider(r)
		return r
	}
	if r := at("warlord", 21, 24000); r.P.Trait != agent.Spoiler {
		t.Errorf("warlord, day 21, leader at 80%%: trait %s\n%s", r.P.Trait, strings.Join(log, "\n"))
	}
	if r := at("warlord", 10, 24000); r.P.Trait == agent.Spoiler {
		t.Errorf("warlord spoils on day 10")
	}
	if r := at("warlord", 21, 1000); r.P.Trait == agent.Spoiler {
		t.Errorf("warlord spoils against a leader at 3%%")
	}
	if r := at("merchant", 21, 24000); r.P.Trait == agent.Spoiler || r.P.Hunts() {
		t.Errorf("merchant turned spoiler")
	}
}

// A scored game without targets (Time only) races the score: each
// ambition that builds a part of it is a win, so a builder keeps its
// bases, and capitals, which isn't built, is drawn again.
func TestAmbitionScoredGame(t *testing.T) {
	scored := world.Wins{Days: 7, Began: day1, Score: true}
	var log []string
	w := dayWorld(t, day1)
	r := rival(t, "raider", "Lyra Imre", 7, w, &log)
	r.P.Ambition = agent.Capitals
	w.Wins = scored
	Reconsider(r)
	if w.Ambition == "capitals" || w.Ambition == "none" || w.Ambition == "" {
		t.Errorf("raider: %q, want a part of the score\n%s", w.Ambition, strings.Join(log, "\n"))
	}
	w = dayWorld(t, day1)
	r = rival(t, "baron", "Oro Wilde", 7, w, &log)
	r.P.Ambition = agent.PlanetBases
	w.Wins = scored
	Reconsider(r)
	if w.Ambition != "bases" {
		t.Errorf("baron: %q, want bases kept\n%s", w.Ambition, strings.Join(log, "\n"))
	}
	// Reconsidered later, nothing is zeroed for want of a target.
	w.Date = day1.AddDate(0, 0, 4)
	w.AmbitionDate = day1.Format(time.DateOnly)
	log = nil
	Reconsider(r)
	if strings.Contains(strings.Join(log, "\n"), "; not a win in this game") {
		t.Errorf("a scored part was turned off\n%s", strings.Join(log, "\n"))
	}
}
