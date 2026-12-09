package replays

import (
	"errors"
	"testing"
)

func TestCheckRange(t *testing.T) {
	rec := &Recording{Tagged: true, DurationMS: 120000}
	for _, c := range []struct {
		start, end int64
		ok         bool
	}{
		{0, 1000, true},
		{60000, 120000, true}, // exactly the cap, at the very end
		{0, 60001, false},     // over the cap
		{-1, 1000, false},
		{119500, 120500, false}, // past the end
		{5000, 5999, false},     // under a second
		{5000, 4000, false},
	} {
		err := CheckRange(rec, c.start, c.end)
		if (err == nil) != c.ok || err != nil && !errors.Is(err, ErrRange) {
			t.Errorf("%d..%d: %v", c.start, c.end, err)
		}
	}
	if err := CheckRange(&Recording{DurationMS: 5000}, 0, 2000); err == nil {
		t.Error("an untagged turn can be clipped")
	}
}

// The viewer starts on a highlight's own range, else a short span at the
// turn's start: a clip is a moment, so the default isn't the longest one.
func TestStartRange(t *testing.T) {
	long := &Recording{Tagged: true, DurationMS: 47 * 60000}
	for _, c := range []struct {
		name       string
		rec        *Recording
		h          *Highlight
		start, end int64
	}{
		{"whole long turn", long, nil, 0, DefaultClip.Milliseconds()},
		{"short turn", &Recording{DurationMS: 4000}, nil, 0, 4000},
		{"highlight", long, &Highlight{StartMS: 600000, EndMS: 616000}, 600000, 616000},
		{"highlight over the cap", long, &Highlight{StartMS: 0, EndMS: 90000}, 0, MaxClip.Milliseconds()},
		{"highlight at the end", &Recording{DurationMS: 5000}, &Highlight{StartMS: 2000, EndMS: 9000}, 2000, 5000},
	} {
		if s, e := StartRange(c.rec, c.h); s != c.start || e != c.end {
			t.Errorf("%s: %d..%d, want %d..%d", c.name, s, e, c.start, c.end)
		}
	}
}
