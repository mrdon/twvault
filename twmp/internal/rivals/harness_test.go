package rivals_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/tw103d/census"
	"github.com/mrdon/twvault/twmp/internal/rivals"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// season is what TestSeason and TestSeasonVictory share: the universe,
// the rivals and their play order, season.tsv, and a count of what went
// wrong. A rival's failed day ends that rival's day, never the season:
// one pod destroyed at login once ended a whole 30-day run. What failed
// is printed in the summary, and a day that returned an error still
// fails the test, so real bugs stay visible.
type season struct {
	t        *testing.T
	n, days  int
	personas []string
	out      string // TWMP_RIVALS_OUT, or the test's temp directory
	logf     func(format string, a ...any)
	v        game.Version
	dir      string
	sysop    *game.Session
	tsv      *os.File
	guard    int // fighters a sector needs to count as area (victory)

	played                       int      // rival-days played
	exited, failed, censusFailed int      // rival-days by what ended them badly
	problems                     []string // the failed ones, for the summary
}

// newSeason reads the season's settings from the environment
// (TWMP_RIVALS_N, _DAYS, _PERSONAS, _KNOBS, _OUT, _VERBOSE) with the
// given defaults, makes the universe and opens season.tsv. nil when the
// season can't run here (an unregistered game).
func newSeason(t *testing.T, defN, defDays int) *season {
	keepCrashes(t)
	s := &season{t: t, n: min(envInt("TWMP_RIVALS_N", defN), len(seasonNames)),
		days: envInt("TWMP_RIVALS_DAYS", defDays), out: os.Getenv("TWMP_RIVALS_OUT"),
		logf: func(string, ...any) {}}
	if s.out == "" {
		s.out = t.TempDir()
	}
	if err := os.MkdirAll(s.out, 0o755); err != nil {
		t.Fatal(err)
	}
	if js := os.Getenv("TWMP_RIVALS_KNOBS"); js != "" {
		if err := knobs.Set(js); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { knobs.K = knobs.Default })
	}
	s.personas = strings.Split(os.Getenv("TWMP_RIVALS_PERSONAS"), ",")
	if s.personas[0] == "" {
		s.personas = []string{"merchant"}
	}
	for _, p := range s.personas {
		if _, ok := rivals.Presets[p]; !ok {
			t.Fatalf("no persona preset %q", p)
		}
	}
	for _, g := range victory.Suggested(max(s.days, victory.FinishDay), 250).Targets {
		if g.Win == victory.Area {
			s.guard = g.Fighters
		}
	}
	s.v, s.dir = newUniverse(t)
	if !strings.HasSuffix(s.v.ID, "-reg") {
		t.Skip("rivals are tuned for registered 1.03d: set TW_1X_KEY")
	}
	s.sysop = &game.Session{Version: s.v, GameDir: s.dir, Caller: game.Caller{Name: "Sysop", Node: 1}}
	if os.Getenv("TWMP_RIVALS_VERBOSE") != "" {
		f, err := os.Create(filepath.Join(s.out, "season.log"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		s.logf = func(format string, a ...any) { fmt.Fprintf(f, format+"\n", a...) }
	}
	f, err := os.Create(filepath.Join(s.out, "season.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	s.tsv = f
	fmt.Fprintln(f, strings.Join(tsvColumns, "\t"))
	return s
}

func (s *season) persona(i int) string { return s.personas[i%len(s.personas)] }

// play plays seat i's day (0-based) and counts how it ended. A failed
// day is logged and counted; the season goes on.
func (s *season) play(day, i int, date time.Time, wins rivals.Wins) (rivals.Report, error) {
	// TWMP_RIVALS_TAP=1 keeps each day's event stream that had failures
	// in TWMP_RIVALS_OUT; TWMP_RIVALS_TAP=all keeps every day's.
	var tap *os.File
	if os.Getenv("TWMP_RIVALS_TAP") != "" {
		tap, _ = os.Create(filepath.Join(s.out, fmt.Sprintf("day%02d-%d.jsonl", day, i+1)))
	}
	rep, err := rivals.PlayDay(context.Background(), rivals.Day{Version: s.v, GameDir: s.dir,
		Name: seasonNames[i], Ship: fmt.Sprintf("Hull %d", i+1), Seed: uint64(envInt("TWMP_RIVALS_SEED", 7)),
		Persona: rivals.Presets[s.persona(i)], MaxTurns: envInt("TWMP_RIVALS_MAX_TURNS", 0), Date: date, Wins: wins,
		Logf: func(f string, a ...any) { s.logf("day %d "+f, append([]any{day}, a...)...) }, Tap: tapOf(tap)})
	if tap != nil {
		tap.Close()
		if err == nil && rep.Failures == 0 && os.Getenv("TWMP_RIVALS_TAP") != "all" {
			os.Remove(tap.Name())
		}
	}
	s.played++
	if strings.Contains(rep.Stopped, "exited") {
		s.exited++
	}
	if err != nil {
		s.failed++
		s.problem("day %d %s: %v", day, seasonNames[i], err)
	}
	return rep, err
}

// census reads the game's files after a rival's day, as the referee
// does; nil, counted, when it can't.
func (s *season) census(day int) *census.Census {
	c, err := census.Read(s.dir)
	if err != nil {
		s.censusFailed++
		s.problem("day %d: census: %v", day, err)
		return nil
	}
	return c
}

func (s *season) problem(format string, a ...any) {
	msg := fmt.Sprintf(format, a...)
	s.problems = append(s.problems, msg)
	s.t.Logf("FAILED %s", msg)
}

// nextDay runs the night. A night that fails leaves no universe to
// play on, so it ends the season (after the summary, deferred).
func (s *season) nextDay(day int) {
	if err := s.sysop.NextDay(func(m string) { s.logf("night %d: %s", day, m) }); err != nil {
		s.t.Fatalf("day %d: next day: %v", day, err)
	}
}

// summary says how many rival-days ended badly, and fails the test for
// those that returned an error. Deferred, so a fatal night prints it
// too.
func (s *season) summary() {
	s.t.Logf("season: %d rival-days; %d ended by the game exiting (a ship destroyed), %d failed, %d censuses failed",
		s.played, s.exited, s.failed, s.censusFailed)
	for _, p := range s.problems {
		s.t.Logf("  %s", p)
	}
	if s.failed+s.censusFailed > 0 {
		s.t.Errorf("%d rival-days failed and %d censuses: see above", s.failed, s.censusFailed)
	}
}
