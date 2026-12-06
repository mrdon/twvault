package rivals_test

import (
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/twmp/internal/rivals"
)

// seasonNames are the rivals of a simulated season, in slot order.
var seasonNames = []string{"Madame Oro", "Krell Ashfang", "Varn Hauler", "Tess Quillon", "Odo Brack",
	"Mira Sol", "Jax Vintner", "Pell Corran", "Ulla Fenn", "Rook Dace"}

// TestSeason plays rivals through many game days in one universe, as
// catch-up would: each day every rival plays all its turns, then the
// game moves to the next day and runs its maintenance. It writes a row
// per rival per day to season.tsv in TWMP_RIVALS_OUT (default: the
// test's temp directory) and logs a summary each week.
//
// Set TWMP_RIVALS_SEASON=1 to run it; TWMP_RIVALS_N (3) rivals,
// TWMP_RIVALS_DAYS (60) days, rivals seeded with TWMP_RIVALS_SEED (7),
// each playing at most TWMP_RIVALS_MAX_TURNS a day (default: all).
// TWMP_RIVALS_KNOBS is a JSON object of knobs (internal/knobs) to play
// by instead of the defaults, for tuning. TWMP_RIVALS_PERSONAS is a
// comma-separated list of persona presets (agent.Presets) given to the
// rivals in slot order, repeating (default "merchant").
// TWMP_RIVALS_TAP=1 keeps each day's event stream that had failures in
// TWMP_RIVALS_OUT; TWMP_RIVALS_TAP=all keeps every day's. A game
// program that fails is kept in TWMP_RIVALS_OUT/crash (keepCrashes).
// Rivals play each day in rivals.Order, as catch-up does. A rival's
// failed day is counted and the season goes on (harness_test.go).
func TestSeason(t *testing.T) {
	if os.Getenv("TWMP_RIVALS_SEASON") == "" {
		t.Skip("set TWMP_RIVALS_SEASON=1")
	}
	s := newSeason(t, 3, 60)
	defer s.summary()
	start := time.Now()
	for day := 1; day <= s.days; day++ {
		date := game.GameNow(s.dir)
		for k, i := range rivals.Order(s.n, date) {
			rep, err := s.play(day, i, date, rivals.Wins{})
			s.row(day, i, k+1, rep, err, s.census(day))
			if day%7 == 0 || day == s.days || day == 1 {
				t.Logf("day %2d %-14s credits %8d holds %3d exp %6d %-22s sectors %4d pair %-18s (%s, %.1fs)",
					day, rep.Name, rep.CreditsAfter, rep.Holds, rep.Experience, rep.Rank, rep.SectorsSeen,
					rep.Pair, rep.Stopped, rep.Wall.Seconds())
			}
		}
		s.nextDay(day)
	}
	t.Logf("%d rivals x %d days in %s", s.n, s.days, time.Since(start).Round(time.Second))
}

// keepCrashes records the season's game programs so that one failing
// (a game exiting with a runtime error, say) leaves its recording,
// screen and files in TWMP_RIVALS_OUT/crash to replay (game.CrashDirEnv;
// docs/replay.md). Seasons hit such failures once in many runs, and
// rerunning one plays differently, so only a kept run can be debugged.
// TWVAULT_CRASH_DIR, if set, wins.
func keepCrashes(t *testing.T) {
	out := os.Getenv("TWMP_RIVALS_OUT")
	if out == "" || os.Getenv(game.CrashDirEnv) != "" {
		return
	}
	t.Setenv(game.CrashDirEnv, filepath.Join(out, "crash"))
}

func tapOf(f *os.File) io.Writer {
	if f == nil {
		return nil
	}
	return f
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
