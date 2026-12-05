package tw103d

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// Photon missiles, replayed on a registered 1.03d session with photons
// on (a 10 second wave): none aboard, buying two at the Hardware
// Emporium, a sector that is not next door, then one fired into the
// sector next door, whose 2,500 guard fighters then let the ship in.
func TestReplayPhoton(t *testing.T) {
	d := replay(t, "103d_photon.jsonl", 27, "photon", `{"sector":230}`)
	if d.OK || d.Reason != events.ReasonRefused {
		t.Errorf("none aboard: %+v", d)
	}
	d = replay(t, "103d_photon.jsonl", 30, "buy", `{"items":{"photon_missiles":2}}`)
	if !d.OK || len(d.Bought) != 1 || d.Bought[0].Item != "photon_missiles" || d.Bought[0].Count != 2 {
		t.Errorf("buy: %+v", d)
	}
	d = replay(t, "103d_photon.jsonl", 53, "photon", `{"sector":999}`)
	if d.OK || d.Reason != events.ReasonRefused {
		t.Errorf("not adjacent: %+v", d)
	}
	d = replay(t, "103d_photon.jsonl", 59, "photon", `{"sector":21}`)
	if !d.OK || d.Sector == nil || *d.Sector != 21 {
		t.Errorf("fire: %+v", d)
	}
	d = replay(t, "103d_photon.jsonl", 64, "move", `{"sector":21}`)
	if !d.OK {
		t.Errorf("moving in on the wave: %+v", d)
	}
}
