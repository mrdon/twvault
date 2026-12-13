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

// TW Events' shareware pause never ends if it starts in an hour's last
// ten seconds (it ignores the hour), as one twmp game's maintenance did
// at 08:59:50: a night starting then must still end, and quickly, with
// the pause skipped rather than sat through.
func TestEventsAtHourEnd(t *testing.T) {
	s := modGame(t)
	enable(t, s, "events")
	now := time.Now()
	s.asOf = time.Date(now.Year(), now.Month(), now.Day(), 8, 59, 55, 0, time.Local)
	defer func() { s.asOf = time.Time{} }()
	var events *dos.Machine // the night's last program: the only add-on's
	s.Started = func(m *dos.Machine) { events = m }
	if _, err := s.maintain(func(string) {}); err != nil {
		t.Fatal(err)
	}
	if events == nil {
		t.Fatal("TW Events did not run")
	}
	// Sitting through the pause takes hundreds of millions.
	if n := events.CPU.Cycles; n > 100_000_000 {
		t.Errorf("TW Events ran %d instructions: its pause was not skipped", n)
	}
}
