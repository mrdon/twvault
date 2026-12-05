package tw103d

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// The evil path's actions, against sessions captured from rivals
// probing it (twmp's rivals tests): jettisoning colonists, a planet
// bust, and a port that remembers a thief.

func TestJettison(t *testing.T) {
	// At Sol, in FedSpace, with 20 colonists aboard.
	d := replay(t, "103d_jettison.jsonl", 16, "jettison", `{}`)
	if d.OK || d.Reason != events.ReasonRefused {
		t.Errorf("in FedSpace: %+v", d)
	}
	// Outside: the day's first jettison, which costs alignment.
	if d := replay(t, "103d_jettison.jsonl", 21, "jettison", `{}`); !d.OK {
		t.Errorf("first: %+v", d)
	}
	// The second, silent.
	if d := replay(t, "103d_jettison.jsonl", 35, "jettison", `{}`); !d.OK {
		t.Errorf("second: %+v", d)
	}
}

func TestDestroyPlanet(t *testing.T) {
	if d := replay(t, "103d_planet_bust.jsonl", 31, "destroy_planet", `{}`); !d.OK {
		t.Errorf("destroy_planet: %+v", d)
	}
}

func TestTradeBustedAgain(t *testing.T) {
	// Docking at the port that just busted the player: busted again.
	d := replay(t, "103d_busted_trade.jsonl", 109, "trade", `{"sell":{"equipment":"all"}}`)
	if d.OK || d.Reason != events.ReasonBusted {
		t.Errorf("trade: %+v", d)
	}
	// Remembered, but not busted this time: an ordinary trade.
	if d := replay(t, "103d_busted_again.jsonl", 36, "trade", `{"sell":{"equipment":"all"}}`); !d.OK {
		t.Errorf("trade after a bust: %+v", d)
	}
}
