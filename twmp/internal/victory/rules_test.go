package victory

import (
	"strings"
	"testing"
	"time"
)

// The game's day counts days played: today is a new day until a call
// on it is saved.
func TestDayNumber(t *testing.T) {
	d := func(day int) time.Time { return time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC) }
	last := d(10)
	for _, c := range []struct {
		name   string
		played int
		last   *time.Time
		today  time.Time
		want   int
	}{
		{"new game", 0, nil, d(14), 1},
		{"played today", 4, &last, time.Date(2026, 12, 10, 23, 0, 0, 0, time.Local), 4},
		{"a week on", 4, &last, d(17), 5},
	} {
		if got := DayNumber(c.played, c.last, c.today); got != c.want {
			t.Errorf("%s: day %d, want %d", c.name, got, c.want)
		}
	}
	r := Rules{Days: 5}
	if s := r.DayText(7); !strings.HasPrefix(s, "Day 5 of 5: the last day") {
		t.Errorf("past the end: %q", s)
	}
	r.Endless = true
	if s := r.DayText(7); !strings.HasPrefix(s, "Day 7, no end date") {
		t.Errorf("endless: %q", s)
	}
}
