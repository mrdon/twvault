package tw103d

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// Scanning a sector's planets before landing, replayed on a rival lab
// probe (registered 1.03d, December 2026): refused before the planet
// scanner is bought (a lone planet would be landed on at once), then
// a sector of one planet, one of three, and a shielded one.
func TestReplayPlanetScan(t *testing.T) {
	if d := replay(t, "103d_planet_scan.jsonl", 14, "planet_scan", `{}`); d.OK || d.Reason != events.ReasonRefused {
		t.Errorf("no scanner: %+v", d)
	}
	for _, seq := range []int64{27, 33, 38} {
		if d := replay(t, "103d_planet_scan.jsonl", seq, "planet_scan", `{}`); !d.OK {
			t.Errorf("seq %d: %+v", seq, d)
		}
	}
}
