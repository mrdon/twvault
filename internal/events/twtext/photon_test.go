package twtext

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// A registered 1.03d session with photon missiles on: the game status
// gives the wave's length; photons bought at the Hardware Emporium; one
// fired into the sector next door, then the parked ship destroyed past
// its guards.
func TestPhoton(t *testing.T) {
	got := decodeSession(t, "103d_photon.jsonl", events.TypeBuy, events.TypeNotice)
	golden(t, "103d_photon.want", got)
	gs := gameIn(t, "103d_photon.jsonl")
	if len(gs) == 0 || gs[0].PhotonWave == nil || *gs[0].PhotonWave != 10 {
		t.Errorf("game status: photon wave %+v", gs)
	}
}

// The login after the night's maintenance swept fighters off the space
// lanes: The Federation's mail names each sector.
func TestLaneCleared(t *testing.T) {
	got := decodeSession(t, "103d_lane_mail.jsonl", events.TypeNotice)
	golden(t, "103d_lane_mail.want", got)
}
