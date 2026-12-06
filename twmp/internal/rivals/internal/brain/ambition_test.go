package brain

import (
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// The 30-day targets (victory.Suggested), money switched on, as a rival
// knows them.
var season = world.Wins{Money: 12_000_000, Experience: 30_000, Bases: 3, BaseLevel: 2, Area: 65, AreaFighters: 50,
	Sectors: 1000, Days: 30, Began: day1}

// A baron that drew area of control on day one turns to bases once its
// planets show it is on the way there and its realm is nowhere: seasons
// had such barons keep area all month.
func TestAmbitionFollowsProgress(t *testing.T) {
	var log []string
	w := dayWorld(t, day1)
	r := rival(t, "baron", "Krell Ashfang", 7, w, &log)
	r.P.Ambition, r.P.Trait = agent.AreaOfControl, agent.Opportunist
	w.Wins = season
	Reconsider(r)
	if w.Ambition != "area" {
		t.Fatalf("day one: %q, want the persona's", w.Ambition)
	}
	w.Date = day1.AddDate(0, 0, 5)
	today := w.Date.Format(time.DateOnly)
	w.Estate.Planets = []*world.Planet{{Number: 3, Sector: 176, Name: "Ashfang Prime", BuildDays: 2, Seen: today}}
	w.Wins = season
	Reconsider(r)
	if w.Ambition != "bases" {
		t.Errorf("day 6, a citadel building and no realm: kept %s, want bases\n%s", w.Ambition, strings.Join(log, "\n"))
	}
	// Without the game's wins it weighs its flavors alone, and those
	// say bases clearly enough too (20 against 11).
	w.Ambition, w.AmbitionDate = "area", day1.Format(time.DateOnly)
	w.Wins = world.Wins{}
	Reconsider(r)
	if w.Ambition != "bases" {
		t.Errorf("no targets: kept %s", w.Ambition)
	}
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
