package game

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/dos"
)

// Prepare runs the enabled mods after the game's own maintenance, and
// only once a day.
func TestModsRunInMaintenance(t *testing.T) {
	s := modGame(t)
	enable(t, s, "roamsd")
	os.Remove(filepath.Join(s.GameDir, lastMaintFile)) // maintenance is due
	before := readTW(t, s, "TWDATA.DAT").int(twStarDockOff)
	var msgs []string
	if err := s.Prepare(func(m string) { msgs = append(msgs, m) }); err != nil {
		t.Fatal(err)
	}
	moved := readTW(t, s, "TWDATA.DAT").int(twStarDockOff)
	if moved == before {
		t.Fatalf("maintenance left the StarDock in sector %d (status %q)", before, msgs)
	}
	if err := s.Prepare(func(string) {}); err != nil {
		t.Fatal(err)
	}
	if again := readTW(t, s, "TWDATA.DAT").int(twStarDockOff); again != moved {
		t.Errorf("the StarDock moved again (%d -> %d) the same day", moved, again)
	}
}

// A session's end runs the after-session mods: TW Events' runtime check.
func TestModsRunAfterSession(t *testing.T) {
	s := modGame(t)
	enable(t, s, "events")
	out := &syncBuf{}
	s.Out, s.In = out, dos.NewInput()
	done := make(chan error, 1)
	go func() { done <- s.Run() }()
	// Hang up once the game is waiting for the trader.
	if quiet(out, done) == "" {
		t.Fatal("the game ended by itself")
	}
	s.In.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Minute):
		t.Fatal("the session didn't end")
	}
	if !logHas(t, s, "TW Events Booted in Runtime Mode") {
		t.Error("TW Events did not run after the session")
	}
}
