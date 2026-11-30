package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestStarTraderPrepare installs Star Trader from the embedded archive and
// runs its first-use setup (scripted SETUP.EXE menu) and daily maintenance.
func TestStarTraderPrepare(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the game's setup programs")
	}
	v, err := Lookup("st1000-0.9b")
	if err != nil {
		t.Fatal(err)
	}
	dirs := Dirs{Data: t.TempDir()}
	if err := dirs.Install(v, func(string) {}); err != nil {
		t.Fatal(err)
	}
	s := &Session{Version: v, GameDir: dirs.GameDir(v)}
	if err := s.Prepare(func(string) {}); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"ST.DAT", "STPLAYER.DAT", "LOCK.DAT"} {
		if _, err := os.Stat(filepath.Join(s.GameDir, f)); err != nil {
			t.Errorf("setup did not create %s: %v", f, err)
		}
	}
	log, err := os.ReadFile(filepath.Join(s.GameDir, "MAINT.LOG"))
	if err != nil || !strings.Contains(string(log), "ran successfully") {
		t.Errorf("maintenance did not run: %q %v", log, err)
	}
	if b, _ := os.ReadFile(filepath.Join(s.GameDir, "ERROR.LOG")); strings.Contains(string(b), "Error Detected") {
		t.Errorf("game logged an error: %q", b)
	}
}

func TestUnlockStarTrader(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "LOCK.DAT")
	if err := unlockStarTrader(dir, 1); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(p, []byte("1,2\r\n"), 0o644)
	if err := unlockStarTrader(dir, 1); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "0,2\r\n" {
		t.Errorf("LOCK.DAT = %q", b)
	}
}
