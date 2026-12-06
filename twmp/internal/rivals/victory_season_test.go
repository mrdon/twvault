package rivals_test

import (
	"maps"
	"os"
	"slices"
	"testing"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/tw103d/census"
	"github.com/mrdon/twvault/twmp/internal/rivals"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// TestSeasonVictory runs rivals' days through the win checks, as the
// referee does a player's turns: a census of the game's files after
// each rival's day (internal/tw103d/census), every rival judged from it
// with victory.Check. It logs the day each rival reaches
// each target: the hook for calibrating victory.Defaults from 30-day
// seasons (TWMP_RIVALS_DAYS=30 TWMP_VICTORY_DEFAULTS=1, personas as in
// TestSeason). The defaults are a new game's, money off: rivals race
// experience, held a day, without a money target to weigh it against.
//
// Rivals play each day in rivals.Order, and a row per rival per day
// goes to season.tsv, as in TestSeason (harness_test.go).
//
// Set TWMP_RIVALS_VICTORY=1 to run it. By default one merchant plays
// one day against a low money target (TWMP_VICTORY_MONEY, 50,000), and
// the test fails unless it gets there.
func TestSeasonVictory(t *testing.T) {
	if os.Getenv("TWMP_RIVALS_VICTORY") == "" {
		t.Skip("set TWMP_RIVALS_VICTORY=1")
	}
	s := newSeason(t, 1, 1)
	defer s.summary()
	calibrate := os.Getenv("TWMP_VICTORY_DEFAULTS") != ""
	rules := victory.Defaults(max(s.days, victory.FinishDay), 250)
	if os.Getenv("TWMP_VICTORY_MONEYON") != "" {
		// Calibration: money switched on at its suggested target, which
		// the defaults leave off.
		if mt, ok := victory.Suggested(max(s.days, victory.FinishDay), 250).Target(victory.Money); ok {
			rules.Targets = append(rules.Targets, mt)
			t.Logf("money on: %+v", mt)
		}
	}
	if !calibrate {
		rules = victory.Rules{Days: 30, Targets: []victory.Target{
			{Win: victory.Money, Amount: int64(envInt("TWMP_VICTORY_MONEY", 50_000))}}}
	}
	// Calibration: TWMP_VICTORY_BASES / TWMP_VICTORY_BASELEVEL replace
	// the bases target, to measure alternatives to the default.
	for i, g := range rules.Targets {
		if g.Win == victory.Bases {
			rules.Targets[i].Amount = int64(envInt("TWMP_VICTORY_BASES", int(g.Amount)))
			rules.Targets[i].Level = envInt("TWMP_VICTORY_BASELEVEL", g.Level)
		}
	}
	wins := winsOf(rules)
	states := make([]map[victory.Win]victory.State, s.n)
	reached := map[string]int{}
	for day := 1; day <= s.days; day++ {
		date := game.GameNow(s.dir)
		if day == 1 {
			wins.Began = date
		}
		for k, i := range rivals.Order(s.n, date) {
			rep, err := s.play(day, i, date, wins)
			c := s.census(day)
			s.row(day, i, k+1, rep, err, c)
			if c == nil {
				continue
			}
			// The census agrees with what the rival knows of its own
			// money (unless its day failed, and it may not know).
			if p, ok := c.Player(seasonNames[i]); err == nil && (!ok || p.Credits != rep.CreditsAfter || p.Bank != rep.Bank) {
				t.Errorf("day %d %s: census has %+v; the rival has %d credits, %d banked",
					day, seasonNames[i], p, rep.CreditsAfter, rep.Bank)
			}
			// Each census judges every rival, as the referee's does.
			for j := range s.n {
				p, ok := c.Player(seasonNames[j])
				if !ok {
					continue
				}
				var prog []victory.Progress
				var evs []victory.Event
				prog, states[j], evs = victory.Check(rules, victory.StandingOf(c, p), date, states[j])
				for _, ev := range evs {
					t.Logf("day %d: %s", day, victory.Bulletin(ev, seasonNames[j]))
					if ev.Kind == victory.Won {
						key := seasonNames[j] + " " + string(ev.Target.Win)
						if _, ok := reached[key]; !ok {
							reached[key] = day
						}
					}
				}
				if j == i {
					for _, p := range prog {
						t.Logf("day %2d %-14s %-10s %10d %5.0f%%", day, seasonNames[j], p.Win, p.Value, p.Share*100)
					}
					t.Logf("day %2d %-14s %s net %d credits %d bank %d fighters %d ship %s focus %s ambition %s turns %d",
						day, seasonNames[j], s.persona(i), rep.CreditsAfter+rep.Bank+rep.Treasury,
						rep.CreditsAfter, rep.Bank, rep.Fighters, rep.ShipType, rep.Focus, rep.Ambition, rep.TurnsUsed)
				}
			}
		}
		s.nextDay(day)
	}
	for _, k := range slices.Sorted(maps.Keys(reached)) {
		t.Logf("%s reached on day %d", k, reached[k])
	}
	if !calibrate && len(reached) == 0 {
		t.Errorf("no rival reached %s", victory.Describe(rules.Targets[0]))
	}
}

// winsOf is the rules as a rival knows them: what the game's page
// shows every player.
func winsOf(rules victory.Rules) rivals.Wins {
	w := rivals.Wins{Days: rules.Days, Sectors: census.Sectors}
	for _, g := range rules.Targets {
		switch g.Win {
		case victory.Money:
			w.Money = g.Amount
		case victory.Experience:
			w.Experience = int(g.Amount)
		case victory.Bases:
			w.Bases, w.BaseLevel = int(g.Amount), g.Level
		case victory.Area:
			w.Area, w.AreaFighters = int(g.Amount), g.Fighters
		}
	}
	return w
}
