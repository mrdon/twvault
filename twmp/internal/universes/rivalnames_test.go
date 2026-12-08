package universes

import (
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/users"
)

// Every name the generator can make is a valid rival name, and a batch
// avoids the names taken and repeats none.
func TestRivalNames(t *testing.T) {
	for _, f := range rivalFirst {
		for _, l := range rivalLast {
			if _, err := users.NormalizeHandle(f + " " + l); err != nil {
				t.Errorf("%s %s: %v", f, l, err)
			}
		}
	}
	taken := RivalNames(1, nil)
	names := RivalNames(MaxRivals, []string{strings.ToUpper(taken[0])})
	if len(names) != MaxRivals {
		t.Fatalf("got %d names", len(names))
	}
	seen := map[string]bool{strings.ToLower(taken[0]): true}
	for _, n := range names {
		if seen[strings.ToLower(n)] {
			t.Errorf("%q repeated or taken", n)
		}
		seen[strings.ToLower(n)] = true
	}
	rs := make([]Rival, len(names))
	for i, n := range names {
		rs[i] = Rival{Name: n, Preset: RandomRivalPresets(len(names))[i]}
	}
	if err := CheckRivals(rs); err != nil {
		t.Error(err)
	}
}
