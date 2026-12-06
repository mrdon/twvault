package rivals_test

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/tw103d/census"
	"github.com/mrdon/twvault/twmp/internal/rivals"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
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
// Set TWMP_RIVALS_VICTORY=1 to run it. By default one merchant plays
// one day against a low money target (TWMP_VICTORY_MONEY, 50,000), and
// the test fails unless it gets there.
func TestSeasonVictory(t *testing.T) {
	if os.Getenv("TWMP_RIVALS_VICTORY") == "" {
		t.Skip("set TWMP_RIVALS_VICTORY=1")
	}
	keepCrashes(t)
	n, days := min(envInt("TWMP_RIVALS_N", 1), len(seasonNames)), envInt("TWMP_RIVALS_DAYS", 1)
	personas := strings.Split(os.Getenv("TWMP_RIVALS_PERSONAS"), ",")
	if personas[0] == "" {
		personas = []string{"merchant"}
	}
	calibrate := os.Getenv("TWMP_VICTORY_DEFAULTS") != ""
	// As TestSeason: knobs to play by, and what each rival did
	// (TWMP_RIVALS_VERBOSE) in season.log in TWMP_RIVALS_OUT.
	if js := os.Getenv("TWMP_RIVALS_KNOBS"); js != "" {
		if err := knobs.Set(js); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { knobs.K = knobs.Default })
	}
	logf := func(string, ...any) {}
	if out := os.Getenv("TWMP_RIVALS_OUT"); out != "" && os.Getenv("TWMP_RIVALS_VERBOSE") != "" {
		f, err := os.Create(filepath.Join(out, "season.log"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		logf = func(format string, a ...any) { fmt.Fprintf(f, format+"\n", a...) }
	}
	rules := victory.Defaults(max(days, victory.FinishDay), 250)
	if !calibrate {
		rules = victory.Rules{Days: 30, Targets: []victory.Target{
			{Win: victory.Money, Amount: int64(envInt("TWMP_VICTORY_MONEY", 50_000))}}}
	}
	wins := winsOf(rules)
	v, dir := newUniverse(t)
	if !strings.HasSuffix(v.ID, "-reg") {
		t.Skip("rivals are tuned for registered 1.03d: set TW_1X_KEY")
	}
	sysop := &game.Session{Version: v, GameDir: dir, Caller: game.Caller{Name: "Sysop", Node: 1}}
	states := make([]map[victory.Win]victory.State, n)
	reached := map[string]int{}
	for day := 1; day <= days; day++ {
		date := game.GameNow(dir)
		if day == 1 {
			wins.Began = date
		}
		for i := range n {
			// TWMP_RIVALS_TAP keeps each day's event stream that had
			// failures in TWMP_RIVALS_OUT (all of them: "all"), as
			// TestSeason does.
			var tap *os.File
			out := os.Getenv("TWMP_RIVALS_OUT")
			if os.Getenv("TWMP_RIVALS_TAP") != "" && out != "" {
				tap, _ = os.Create(filepath.Join(out, fmt.Sprintf("day%02d-%d.jsonl", day, i+1)))
			}
			rep, err := rivals.PlayDay(context.Background(), rivals.Day{Version: v, GameDir: dir,
				Name: seasonNames[i], Ship: fmt.Sprintf("Hull %d", i+1), Seed: uint64(envInt("TWMP_RIVALS_SEED", 7)),
				Persona: rivals.Presets[personas[i%len(personas)]], MaxTurns: envInt("TWMP_RIVALS_MAX_TURNS", 0),
				Date: date, Wins: wins, Logf: func(f string, a ...any) { logf("day %d "+f, append([]any{day}, a...)...) }, Tap: tapOf(tap)})
			if tap != nil {
				tap.Close()
				if err == nil && rep.Failures == 0 && os.Getenv("TWMP_RIVALS_TAP") != "all" {
					os.Remove(tap.Name())
				}
			}
			if err != nil {
				t.Fatalf("day %d %s: %v", day, seasonNames[i], err)
			}
			c, err := census.Read(dir)
			if err != nil {
				t.Fatal(err)
			}
			// The census agrees with what the rival knows of its own money.
			if p, ok := c.Player(seasonNames[i]); !ok || p.Credits != rep.CreditsAfter || p.Bank != rep.Bank {
				t.Errorf("day %d %s: census has %+v; the rival has %d credits, %d banked",
					day, seasonNames[i], p, rep.CreditsAfter, rep.Bank)
			}
			// Each census judges every rival, as the referee's does.
			for j := range n {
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
						day, seasonNames[j], personas[i%len(personas)], rep.CreditsAfter+rep.Bank+rep.Treasury,
						rep.CreditsAfter, rep.Bank, rep.Fighters, rep.ShipType, rep.Focus, rep.Ambition, rep.TurnsUsed)
				}
			}
		}
		if err := sysop.NextDay(func(string) {}); err != nil {
			t.Fatalf("day %d: next day: %v", day, err)
		}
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
