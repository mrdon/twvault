package rivals_test

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/tw103d/fixes"
	"github.com/mrdon/twvault/internal/tw103d/settings"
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
	// As twmp's new games: BIGBANG's defaults but 250 turns a day.
	vals := settings.Defaults()
	vals["turns_per_day"] = envInt("TWMP_RIVALS_TURNS_PER_DAY", 250)
	// The StarDock's sector in the game status (V): rivals find it at
	// once, so a season turns less on luck.
	vals["show_stardock"] = envInt("TWMP_RIVALS_SHOW_STARDOCK", 1)
	// Photon missiles' wave in seconds: off by default, as in 1.03d.
	vals["photon_duration"] = envInt("TWMP_RIVALS_PHOTON", 0)
	if err := settings.Write(s.GameDir, vals); err != nil {
		t.Fatal(err)
	}
	// New twmp games get every bug fix. The seasons take only the one
	// against a crash (a path check to a sector next door, by an escape
	// pod or the maintenance's towing: KNOWN_BUGS.md), so the exploit
	// fixes stay out of the rivals' tuning.
	if err := fixes.Apply(s.GameDir, []string{"path-walk"}); err != nil {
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
// after another in one universe, as catch-up runs them, and logs the
// ports each traded at, to see whether rivals with the same start
// spread over pairs. Set TWMP_RIVALS_BENCH=1 to run it; TWMP_RIVALS_N
// (10), TWMP_RIVALS_TURNS (50), TWMP_RIVALS_MAXBUSY (0: no limit;
// production runs 0.5) and TWMP_RIVALS_PERSONAS (presets in slot
// order, repeating; default merchant) tune it.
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
	personas := strings.Split(os.Getenv("TWMP_RIVALS_PERSONAS"), ",")
	if personas[0] == "" {
		personas = []string{"merchant"}
	}
	var total, cpu time.Duration
	var instr uint64
	date := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC) // a fixed day, so runs choose alike
	for i := range n {
		rep, err := rivals.PlayDay(context.Background(), rivals.Day{Version: v, GameDir: dir,
			Name: "Rival " + strconv.Itoa(i+1), Ship: "Ship " + strconv.Itoa(i+1), Seed: 42,
			Persona: rivals.Presets[personas[i%len(personas)]],
			Date:    date, MaxTurns: turns, MaxBusy: busy, Logf: logf})
		if err != nil {
			t.Errorf("rival %d: %v", i+1, err)
		}
		t.Logf("%-9s %5.1fs wall %5.1fs cpu %6.1fM instr  turns %3d  trades %3d  credits %6d -> %6d  actions %4d  failures %d  (%s)  %s/%s focus %s ports %s",
			rep.Name, rep.Wall.Seconds(), rep.CPU.Seconds(), float64(rep.Instructions)/1e6, rep.TurnsUsed,
			rep.Trades, rep.CreditsBefore, rep.CreditsAfter, rep.Actions, rep.Failures, rep.Stopped,
			personas[i%len(personas)], rep.Persona.Trait, rep.Focus, rep.Ports)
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
