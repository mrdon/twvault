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
