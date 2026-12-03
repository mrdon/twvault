package game

import (
	"slices"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/dos"
)

func TestMissedDays(t *testing.T) {
	v, _ := Lookup("1.03d")
	dir := t.TempDir()
	if n := MissedDays(v, dir); n != 1 {
		t.Errorf("never maintained: %d missed days, want 1", n)
	}
	for _, back := range []int{0, 1, 5} {
		if err := writeMaintained(dir, time.Now().AddDate(0, 0, -back)); err != nil {
			t.Fatal(err)
		}
		if n := MissedDays(v, dir); n != back {
			t.Errorf("maintained %d days ago: %d missed days", back, n)
		}
	}
	// Ahead of the game's calendar (a clock moved back): nothing owed.
	if err := writeMaintained(dir, time.Now().AddDate(0, 0, 2)); err != nil {
		t.Fatal(err)
	}
	if n := MissedDays(v, dir); n != 0 {
		t.Errorf("maintained in the future: %d missed days", n)
	}
	if err := setDayOffset(dir, 3); err != nil {
		t.Fatal(err)
	}
	if n := MissedDays(v, dir); n != 1 {
		t.Errorf("game three days ahead, maintained two ahead: %d missed days", n)
	}
	noDaily := v
	noDaily.Daily = nil
	if n := MissedDays(noDaily, t.TempDir()); n != 0 {
		t.Errorf("a version with no maintenance owes %d days", n)
	}
}

// Three missed days run EXTERN three times, each on its own date, oldest
// first; a cap keeps only the latest days.
func TestCatchUp(t *testing.T) {
	s := modGame(t)
	today := time.Now()
	if err := writeMaintained(s.GameDir, today.AddDate(0, 0, -3)); err != nil {
		t.Fatal(err)
	}
	var dates []string
	s.Started = func(m *dos.Machine) { dates = append(dates, m.Now().Format("2006-01-02")) }
	n, err := s.CatchUp(0, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{day(today, -2), day(today, -1), day(today, 0)}
	if n != 3 || !slices.Equal(dates, want) {
		t.Errorf("ran %d days on %q, want %q", n, dates, want)
	}
	if !MaintainedToday(s.GameDir) || MissedDays(s.Version, s.GameDir) != 0 {
		t.Error("not maintained today after catching up")
	}
	if s.now().Format("2006-01-02") != day(today, 0) {
		t.Error("the session's clock stayed in the past")
	}

	if err := writeMaintained(s.GameDir, today.AddDate(0, 0, -10)); err != nil {
		t.Fatal(err)
	}
	dates = nil
	if n, err := s.CatchUp(2, func(string) {}); err != nil || n != 2 {
		t.Fatalf("capped at 2: ran %d, %v", n, err)
	}
	if want := []string{day(today, -1), day(today, 0)}; !slices.Equal(dates, want) {
		t.Errorf("capped catch-up ran on %q, want %q", dates, want)
	}
	if n, err := s.CatchUp(0, func(string) {}); err != nil || n != 0 {
		t.Errorf("caught up already: ran %d, %v", n, err)
	}
}

func day(t time.Time, add int) string { return t.AddDate(0, 0, add).Format("2006-01-02") }
