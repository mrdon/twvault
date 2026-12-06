package tw103d

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// Evicting the ships asleep in a citadel, replayed on rival lab probes
// (December 2026): from the planet prompt after landing unclaimed at
// level 1 or claimed after an invasion, from inside the citadel, and
// a citadel with nobody asleep in it.
func TestReplayEvict(t *testing.T) {
	if d := replay(t, "103d_invade.jsonl", 30, "evict", `{}`); !d.OK {
		t.Errorf("from the planet prompt: %+v", d)
	}
	if d := replay(t, "103d_citadel_evict.jsonl", 17, "evict", `{}`); !d.OK {
		t.Errorf("from the citadel: %+v", d)
	}
	if d := replay(t, "103d_planet_claim.jsonl", 36, "evict", `{}`); d.OK || d.Reason != events.ReasonNoTarget {
		t.Errorf("nobody asleep: %+v", d)
	}
}
