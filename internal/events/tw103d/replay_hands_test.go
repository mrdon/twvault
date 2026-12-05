package tw103d

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// Planets changing hands and the top citadel levels, replayed on
// sessions rivals played on registered 1.03d (December 2026 probes).

// Landing by name among five planets: every row of the registry is
// found, not every other one.
func TestReplayLandAmongMany(t *testing.T) {
	for _, c := range []struct {
		file  string
		start int64
		name  string
		want  int
	}{
		{"103d_planet_claim.jsonl", 24, "Zed Field", 5},
		{"103d_planet_claim.jsonl", 32, "Zed Fort", 4},
		{"103d_planet_claim.jsonl", 39, "Zed Ruin", 6},
		{"103d_planet_corp.jsonl", 50, "Krell World", 6},
	} {
		d := replay(t, c.file, c.start, "land", `{"name":"`+c.name+`"}`)
		if !d.OK || d.Planet == nil || *d.Planet != c.want {
			t.Errorf("%s: %+v", c.name, d)
		}
	}
}

func TestReplayClaimOthers(t *testing.T) {
	// No citadel, then a level 1 citadel: claimed at once.
	for _, start := range []int64{26, 34} {
		if d := replay(t, "103d_planet_claim.jsonl", start, "claim", `{}`); !d.OK {
			t.Errorf("claim at %d: %+v", start, d)
		}
	}
	if d := replay(t, "103d_planet_claim.jsonl", 41, "destroy_planet", `{}`); !d.OK {
		t.Errorf("destroy_planet: %+v", d)
	}
}

// A corporation's member is asked whose a planet is: the corp's (C)
// with corp, the player's own (P) without.
func TestReplayCorpPlanets(t *testing.T) {
	if d := replay(t, "103d_planet_corp.jsonl", 28, "claim", `{"corp":true}`); !d.OK {
		t.Errorf("for the corp: %+v", d)
	}
	if d := replay(t, "103d_planet_corp.jsonl", 34, "claim", `{}`); !d.OK {
		t.Errorf("personal: %+v", d)
	}
	if d := replay(t, "103d_planet_corp.jsonl", 44, "genesis", `{"name":"Krell World","corp":true}`); !d.OK {
		t.Errorf("genesis: %+v", d)
	}
	d := replay(t, "103d_planet_corp.jsonl", 48, "genesis", `{"name":"Krell Own"}`)
	if d.OK || d.Reason != events.ReasonRefused || d.Error != "Sorry, there can only be 5 planets in one sector." {
		t.Errorf("sector full: %+v", d)
	}
}

func TestReplayCitadelTop(t *testing.T) {
	if d := replay(t, "103d_citadel_l4.jsonl", 26, "build_citadel", `{}`); !d.OK {
		t.Errorf("level 4: %+v", d)
	}
	for _, c := range []struct {
		file  string
		start int64
		err   string
	}{
		{"103d_citadel_busy.jsonl", 14, "You may not upgrade while the Planetary TransWarp Drive System is being built."},
		{"103d_citadel_l5.jsonl", 26, "This Citadel cannot be upgraded further."},
		{"103d_citadel_l4_needs.jsonl", 14, "You need 3,000,000 Colonists. You need 1000 units of Fuel Ore. " +
			"You need 1200 units of Organics. You need 1000 units of Equipment."},
	} {
		d := replay(t, c.file, c.start, "build_citadel", `{}`)
		if d.OK || d.Reason != events.ReasonRefused || d.Error != c.err {
			t.Errorf("%s: %+v", c.file, d)
		}
	}
}
