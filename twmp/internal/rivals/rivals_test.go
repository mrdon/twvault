package rivals_test

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/twmp/internal/rivals"
)

// newUniverse makes a fresh 1.03d universe from twvault's seed (the
// registered copy when TW_1X_KEY is set) and returns its version and
// game directory.
func newUniverse(t testing.TB) (game.Version, string) {
	t.Helper()
	v, err := game.Lookup("1.03d-reg")
	if err != nil {
		v, err = game.Lookup("1.03d")
	}
	if err != nil {
		t.Fatal(err)
	}
	dirs := game.Dirs{Data: t.TempDir()}
	if err := dirs.Install(v, func(string) {}); err != nil {
		t.Fatal(err)
	}
	s := &game.Session{Version: v, GameDir: dirs.GameDir(v), Caller: game.Caller{Name: "Sysop", Node: 1}}
	seed, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "static", "seeds", v.SeedID()+".zip"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplySeed(seed); err != nil {
		t.Fatal(err)
	}
	if err := s.Prepare(func(string) {}); err != nil {
		t.Fatal(err)
	}
	return v, s.GameDir
}

// A rival makes a trader, plays a short day from events alone, and
// quits with the game saved.
func TestRivalPlaysADay(t *testing.T) {
	if testing.Short() {
		t.Skip("plays a session on the emulator")
	}
	v, dir := newUniverse(t)
	rep, err := rivals.PlayDay(context.Background(), rivals.Day{Version: v, GameDir: dir,
		Name: "Madame Oro", Ship: "Golden Scale", Seed: 1, Date: time.Now(), MaxTurns: 30, Logf: t.Logf})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%+v", rep)
	if rep.TurnsUsed < 20 {
		t.Errorf("used %d turns, want most of 30", rep.TurnsUsed)
	}
	if rep.TurnsLeft <= 0 {
		t.Errorf("turns left %d: the status after login was never read", rep.TurnsLeft)
	}
}

// TestBenchmarkRivals times N rivals each playing a day of T turns, one
// after another in one universe, as catch-up runs them. Set
// TWMP_RIVALS_BENCH=1 to run it; TWMP_RIVALS_N (10), TWMP_RIVALS_TURNS
// (50) and TWMP_RIVALS_MAXBUSY (0: no limit; production runs 0.5) tune
// it.
func TestBenchmarkRivals(t *testing.T) {
	if os.Getenv("TWMP_RIVALS_BENCH") == "" {
		t.Skip("set TWMP_RIVALS_BENCH=1")
	}
	n, turns := envInt("TWMP_RIVALS_N", 10), envInt("TWMP_RIVALS_TURNS", 50)
	busy, _ := strconv.ParseFloat(os.Getenv("TWMP_RIVALS_MAXBUSY"), 64)
	v, dir := newUniverse(t)
	logf := func(string, ...any) {}
	if os.Getenv("TWMP_RIVALS_VERBOSE") != "" {
		logf = t.Logf
	}
	var total, cpu time.Duration
	var instr uint64
	for i := range n {
		rep, err := rivals.PlayDay(context.Background(), rivals.Day{Version: v, GameDir: dir,
			Name: "Rival " + strconv.Itoa(i+1), Ship: "Ship " + strconv.Itoa(i+1), Seed: 42,
			Date: time.Now(), MaxTurns: turns, MaxBusy: busy, Logf: logf})
		if err != nil {
			t.Errorf("rival %d: %v", i+1, err)
		}
		t.Logf("%-9s %5.1fs wall %5.1fs cpu %6.1fM instr  turns %3d  trades %3d  credits %6d -> %6d  actions %4d  failures %d  (%s)",
			rep.Name, rep.Wall.Seconds(), rep.CPU.Seconds(), float64(rep.Instructions)/1e6, rep.TurnsUsed,
			rep.Trades, rep.CreditsBefore, rep.CreditsAfter, rep.Actions, rep.Failures, rep.Stopped)
		total += rep.Wall
		cpu += rep.CPU
		instr += rep.Instructions
	}
	t.Logf("%d rivals x %d turns (MaxBusy %v): %.1fs wall, %.1fs cpu, %.0fM instructions; %.1fs per rival",
		n, turns, busy, total.Seconds(), cpu.Seconds(), float64(instr)/1e6, total.Seconds()/float64(n))
}

func envInt(name string, def int) int {
	if n, err := strconv.Atoi(os.Getenv(name)); err == nil && n > 0 {
		return n
	}
	return def
}
