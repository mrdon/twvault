package rivals_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/twmp/internal/rivals"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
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
func TestSeason(t *testing.T) {
	if os.Getenv("TWMP_RIVALS_SEASON") == "" {
		t.Skip("set TWMP_RIVALS_SEASON=1")
	}
	keepCrashes(t)
	maxTurns := envInt("TWMP_RIVALS_MAX_TURNS", 0) // 0: all but a few
	n, days := min(envInt("TWMP_RIVALS_N", 3), len(seasonNames)), envInt("TWMP_RIVALS_DAYS", 60)
	out := os.Getenv("TWMP_RIVALS_OUT")
	if out == "" {
		out = t.TempDir()
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	tsv, err := os.Create(filepath.Join(out, "season.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	defer tsv.Close()
	fmt.Fprintln(tsv, "day\trival\tturns\ttrades\tcredits_before\tcredits_after\tholds\texperience\trank\tsectors\tpair\tfailures\tstopped\twall_s\terror\tbank\tship\tfighters\tshields\tstardock\tprofit\tsold\tpersona\tkills\tloot\tkilled_by\tfocus\tambition\ttrait\tports\thunt_turns\tattacks\tfighters_lost\tfighters_bought\tplanets\tcitadel\ttreasury\tcolonists\talignment\tsteals\tstolen\tbusts\tplanets_busted\tcloaked\tcommissioned\tdrive\tjumps\testate_turns\tproduct_sales\tinterest\tcitadel_slept")
	logf := func(string, ...any) {}
	if os.Getenv("TWMP_RIVALS_VERBOSE") != "" {
		f, err := os.Create(filepath.Join(out, "season.log"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		logf = func(format string, a ...any) { fmt.Fprintf(f, format+"\n", a...) }
	}

	if js := os.Getenv("TWMP_RIVALS_KNOBS"); js != "" {
		if err := knobs.Set(js); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { knobs.K = knobs.Default })
	}
	personas := strings.Split(os.Getenv("TWMP_RIVALS_PERSONAS"), ",")
	if personas[0] == "" {
		personas = []string{"merchant"}
	}
	for _, p := range personas {
		if _, ok := rivals.Presets[p]; !ok {
			t.Fatalf("no persona preset %q", p)
		}
	}
	v, dir := newUniverse(t)
	if !strings.HasSuffix(v.ID, "-reg") {
		t.Skip("rivals are tuned for registered 1.03d: set TW_1X_KEY")
	}
	sysop := &game.Session{Version: v, GameDir: dir, Caller: game.Caller{Name: "Sysop", Node: 1}}
	start := time.Now()
	for day := 1; day <= days; day++ {
		date := game.GameNow(dir)
		for i := range n {
			var tap *os.File
			if os.Getenv("TWMP_RIVALS_TAP") != "" {
				tap, _ = os.Create(filepath.Join(out, fmt.Sprintf("day%02d-%d.jsonl", day, i+1)))
			}
			rep, err := rivals.PlayDay(context.Background(), rivals.Day{Version: v, GameDir: dir,
				Name: seasonNames[i], Ship: fmt.Sprintf("Hull %d", i+1), Seed: uint64(envInt("TWMP_RIVALS_SEED", 7)),
				Persona: rivals.Presets[personas[i%len(personas)]], MaxTurns: maxTurns, Date: date,
				Logf: func(f string, a ...any) { logf("day %d "+f, append([]any{day}, a...)...) }, Tap: tapOf(tap)})
			if tap != nil {
				tap.Close()
				// Keep only the days worth a look, or every day with
				// TWMP_RIVALS_TAP=all.
				if err == nil && rep.Failures == 0 && os.Getenv("TWMP_RIVALS_TAP") != "all" {
					os.Remove(tap.Name())
				}
			}
			errText := ""
			if err != nil {
				errText = err.Error()
				t.Errorf("day %d %s: %v", day, rep.Name, err)
			}
			fmt.Fprintf(tsv, "%d\t%s\t%d\t%d\t%d\t%d\t%d\t%d\t%s\t%d\t%s\t%d\t%s\t%.1f\t%s\t%d\t%s\t%d\t%d\t%d\t%d\t%d\t%s\t%d\t%d\t%s\t%s\t%s\t%s\t%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\n", day, rep.Name,
				rep.TurnsUsed, rep.Trades, rep.CreditsBefore, rep.CreditsAfter, rep.Holds, rep.Experience,
				rep.Rank, rep.SectorsSeen, rep.Pair, rep.Failures, rep.Stopped, rep.Wall.Seconds(), errText,
				rep.Bank, rep.ShipType, rep.Fighters, rep.Shields, rep.StarDock, rep.Profit, rep.Sold,
				personas[i%len(personas)], rep.Kills, rep.Loot, rep.KilledBy, rep.Focus, rep.Ambition,
				rep.Persona.Trait, rep.Ports, rep.HuntTurns, rep.Attacks, rep.FightersLost, rep.FightersBought,
				rep.Planets, rep.Citadel, rep.Treasury, rep.Colonists,
				rep.Alignment, rep.Steals, rep.Stolen, rep.Busts, rep.PlanetsBusted, b2i(rep.Cloaked),
				b2i(rep.Commissioned), b2i(rep.Drive), rep.Jumps, rep.EstateTurns, rep.ProductSales, rep.InterestEarned, b2i(rep.Slept))
			if day%7 == 0 || day == days || day == 1 {
				t.Logf("day %2d %-14s credits %8d holds %3d exp %6d %-22s sectors %4d pair %-18s (%s, %.1fs)",
					day, rep.Name, rep.CreditsAfter, rep.Holds, rep.Experience, rep.Rank, rep.SectorsSeen,
					rep.Pair, rep.Stopped, rep.Wall.Seconds())
			}
		}
		tsv.Sync()
		if err := sysop.NextDay(func(m string) { logf("night %d: %s", day, m) }); err != nil {
			t.Fatalf("day %d: next day: %v", day, err)
		}
	}
	t.Logf("%d rivals x %d days in %s", n, days, time.Since(start).Round(time.Second))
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
