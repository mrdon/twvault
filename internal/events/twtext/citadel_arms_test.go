package twtext

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// What a citadel's levels arm, from sessions rivals played on
// registered 1.03d (December 2026 probes): a raider landing on level 1
// to 3 planets (a level 2 one's fighters fought first; a level 3 one's
// cannon set to 50% and its fighters to 100%), the owner swapping ships
// with a trader asleep in the citadel, the planetary TransWarp refused
// three ways then jumping, and a trader waking in a citadel the planet
// took along.
func TestCitadelArms(t *testing.T) {
	var got string
	for _, f := range []string{"103d_citadel_evict.jsonl", "103d_citadel_exchange.jsonl",
		"103d_planet_warp.jsonl", "103d_citadel_wake.jsonl"} {
		got += decodeSession(t, f, events.TypePlanet, events.TypeNotice)
	}
	golden(t, "103d_citadel_arms.want", got)
}
