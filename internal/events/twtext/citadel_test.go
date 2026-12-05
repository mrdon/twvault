package twtext

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// Citadels from sessions a rival played on the emulator: the planet
// display's citadel lines (none, one under construction, a level with
// its treasury and the next level building), builds begun, and the
// treasury's balance and transfers.
func TestCitadel(t *testing.T) {
	var got string
	for _, f := range []string{"103d_citadel_none.jsonl", "103d_citadel_build.jsonl", "103d_citadel.jsonl",
		"103d_citadel_days.jsonl"} {
		got += decodeSession(t, f, events.TypePlanet, events.TypeTreasury, events.TypeNotice)
	}
	golden(t, "103d_citadel.want", got)
}
