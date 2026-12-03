package news

import (
	"reflect"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/events"
)

// Movement is measured against the rankings listed after the viewer's
// own last turn: who climbed, fell or arrived since.
func TestCompare(t *testing.T) {
	r := func(names ...string) []events.Ranked {
		var out []events.Ranked
		for i, n := range names {
			out = append(out, events.Ranked{Rank: i + 1, Name: n})
		}
		return out
	}
	s := compare(r("Kestrel", "Zed", "Ann", "Newcomer"), r("Zed", "Ann", "Kestrel"), time.Now())
	want := []string{"Kestrel climbed to #1", "Zed fell to #2", "Ann fell to #3", "Newcomer joined at #4"}
	if !reflect.DeepEqual(s.Moves, want) {
		t.Errorf("moves %q, want %q", s.Moves, want)
	}
	if !s.Traders[0].Up() || s.Traders[0].Was != 3 || !s.Traders[1].Down() || s.Traders[3].Was != 0 {
		t.Errorf("traders %+v", s.Traders)
	}
	if s := compare(r("Kestrel"), nil, time.Now()); s.Since || len(s.Moves) != 0 {
		t.Errorf("no baseline (the viewer hasn't played): %+v", s)
	}
}
