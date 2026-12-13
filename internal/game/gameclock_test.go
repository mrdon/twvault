package game

import (
	"testing"
	"time"
)

// A pinned calendar holds the game's date wherever the host's goes, owes
// maintenance by the pinned date, and unpins without going backwards.
func TestPinnedCalendar(t *testing.T) {
	v, _ := Lookup("1.03d")
	dir := t.TempDir()
	today := time.Now()
	ahead := today.AddDate(0, 0, 4)
	if err := PinCalendar(dir, ahead); err != nil {
		t.Fatal(err)
	}
	if got := GameNow(dir).Format("2006-01-02"); got != day(ahead, 0) {
		t.Errorf("pinned game's date %s, want %s", got, day(ahead, 0))
	}
	if n := DayOffset(dir); n != 4 {
		t.Errorf("pinned 4 days ahead: offset %d", n)
	}
	if err := writeMaintained(dir, ahead.AddDate(0, 0, -1)); err != nil {
		t.Fatal(err)
	}
	if n := MissedDays(v, dir); n != 1 {
		t.Errorf("pinned the day after the last maintenance: %d missed days, want 1", n)
	}

	if err := UnpinCalendar(dir); err != nil {
		t.Fatal(err)
	}
	if _, ok := PinnedDay(dir); ok {
		t.Error("still pinned after UnpinCalendar")
	}
	if got := GameNow(dir).Format("2006-01-02"); got != day(ahead, 0) {
		t.Errorf("unpinned game's date %s, want it kept at %s", got, day(ahead, 0))
	}

	// A pin in the past unpins to the host's today.
	if err := PinCalendar(dir, today.AddDate(0, 0, -3)); err != nil {
		t.Fatal(err)
	}
	if got := GameNow(dir).Format("2006-01-02"); got != day(today, -3) {
		t.Errorf("pinned in the past: date %s, want %s", got, day(today, -3))
	}
	if err := UnpinCalendar(dir); err != nil {
		t.Fatal(err)
	}
	if got := GameNow(dir).Format("2006-01-02"); got != day(today, 0) {
		t.Errorf("unpinned from the past: date %s, want today %s", got, day(today, 0))
	}
	if err := UnpinCalendar(dir); err != nil {
		t.Errorf("unpinning an unpinned calendar: %v", err)
	}
}

// On a pinned calendar the host's date doesn't turn the game's days;
// pinning the next day does, refilling the trader's turns once that
// night's maintenance has run, as a host ending the day early does.
func TestPinnedNextDay(t *testing.T) {
	s := modGame(t) // a trader who has played today
	spent := traderTurns(t, s, "Tester")
	today := GameNow(s.GameDir)
	if err := PinCalendar(s.GameDir, today); err != nil {
		t.Fatal(err)
	}
	visit(t, s)
	if again := traderTurns(t, s, "Tester"); again != spent {
		t.Fatalf("pinning today changed the turns %d -> %d", spent, again)
	}
	if err := PinCalendar(s.GameDir, today.AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}
	n, err := s.CatchUp(0, func(string) {})
	if err != nil || n != 1 {
		t.Fatalf("caught up %d nights (%v), want 1", n, err)
	}
	visit(t, s)
	if fresh := traderTurns(t, s, "Tester"); fresh <= spent {
		t.Errorf("turns %d on the pinned next day, %d before", fresh, spent)
	}
}

func TestClearOfHourEnd(t *testing.T) {
	at := func(h, m, s int) time.Time { return time.Date(2026, 12, 12, h, m, s, 0, time.UTC) }
	for _, c := range []struct{ in, want time.Time }{
		{at(8, 58, 59), at(8, 58, 59)},
		{at(8, 59, 0), at(9, 0, 0)},
		{at(8, 59, 55), at(9, 0, 0)},
		{at(23, 59, 50), time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)},
	} {
		if got := clearOfHourEnd(c.in); !got.Equal(c.want) {
			t.Errorf("clearOfHourEnd(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}
