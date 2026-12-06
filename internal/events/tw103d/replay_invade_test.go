package tw103d

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// Invading other traders' planets, replayed on a rival lab probe
// (December 2026): the planet's fighters stop the landing from level 2
// up, the raider retreats or attacks them round by round, and lands
// once they are gone; a level 5 planet's shields fall first.
func TestReplayInvade(t *testing.T) {
	const f = "103d_invade.jsonl"
	// Level 2: blocked, then retreat (the ship lifts off where it was).
	d := replay(t, f, 44, "land", `{"name":"Bob Home"}`)
	if d.OK || d.Reason != events.ReasonBlocked || d.Sector == nil || *d.Sector != 400 {
		t.Errorf("land at the planet's fighters: %+v", d)
	}
	if d := replay(t, f, 46, "retreat", `{}`); !d.OK || *d.Sector != 400 {
		t.Errorf("retreat: %+v", d)
	}
	// A round leaves the encounter waiting; "max" sends all the ship
	// has, within the prompt's four digits, and lands.
	if d := replay(t, f, 50, "attack", `{"fighters":300}`); !d.OK || d.Planet != nil {
		t.Errorf("a round: %+v", d)
	}
	if d := replay(t, f, 54, "attack", `{"fighters":"max"}`); !d.OK || d.Planet == nil || *d.Planet != 5 {
		t.Errorf("the last round: %+v", d)
	}
	// Level 3: the cannon's blast and the planet's attack pause first.
	if d := replay(t, f, 86, "land", `{"name":"Cy Home"}`); d.Reason != events.ReasonBlocked {
		t.Errorf("land under the cannon: %+v", d)
	}
	// Level 5: the shields, then the fighters.
	if d := replay(t, f, 137, "land", `{}`); d.Reason != events.ReasonBlocked {
		t.Errorf("land at the shields: %+v", d)
	}
	if d := replay(t, f, 138, "attack", `{"fighters":500}`); !d.OK {
		t.Errorf("at the shields: %+v", d)
	}
	if d := replay(t, f, 140, "attack", `{"fighters":"max"}`); !d.OK || d.Planet != nil {
		t.Errorf("the last shields: %+v", d)
	}
	// Level 1: anyone lands and empties the treasury, unclaimed.
	if d := replay(t, f, 24, "treasury", `{"withdraw":"all"}`); !d.OK {
		t.Errorf("treasury: %+v", d)
	}
	// A BattleShip's "max" is the fighters it has left.
	if d := replay(t, "103d_invade_battleship.jsonl", 21, "attack", `{"fighters":"max"}`); !d.OK || *d.Planet != 8 {
		t.Errorf("battleship: %+v", d)
	}
}
