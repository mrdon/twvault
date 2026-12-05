package tw103d

import "testing"

// The planetary TransWarp and remaining overnight in a citadel, replayed
// on sessions rivals played on registered 1.03d (December 2026 probes).

// Too little fuel ore for 11 hops (4,000: 10), a level 3 citadel with no
// drive, no fighters of the player's at the target, then a jump of 10
// hops to the player's fighters.
func TestReplayPlanetWarp(t *testing.T) {
	for _, c := range []struct {
		start  int64
		sector string
		err    string
	}{
		{14, "400", "You do not have enough Fuel Ore on this planet to make the jump."},
		{21, "117", "This Citadel does not have a Planetary TransWarp Drive system."},
		{27, "486", `You do not have any fighters in Sector 486. Your own fighters must be in the destination to make a safe jump. You cannot "Blind Jump" a planet.`},
	} {
		d := replay(t, "103d_planet_warp.jsonl", c.start, "planet_warp", `{"sector":`+c.sector+`}`)
		if d.OK || d.Reason != "refused" || d.Error != c.err {
			t.Errorf("%d to %s: %+v", c.start, c.sector, d)
		}
	}
	d := replay(t, "103d_planet_warp.jsonl", 31, "planet_warp", `{"sector":117}`)
	if !d.OK || d.Sector == nil || *d.Sector != 117 {
		t.Errorf("jump: %+v", d)
	}
}

// No citadel to sleep in, then a level 4 one: the game exits after the
// answers. The next login wakes on the planet, which jumped overnight
// to 117 with the sleeper aboard.
func TestReplayRemain(t *testing.T) {
	d := replay(t, "103d_citadel_remain.jsonl", 15, "remain", `{}`)
	if d.OK || d.Reason != "refused" || d.Error != "no citadel on this planet" {
		t.Errorf("no citadel: %+v", d)
	}
	d = replay(t, "103d_citadel_remain.jsonl", 21, "remain", `{}`)
	if !d.OK || *d.Sector != 300 {
		t.Errorf("remain: %+v", d)
	}
	// An Imperial StarShip: no question about trading ships.
	d = replay(t, "103d_citadel_remain_iss.jsonl", 12, "remain", `{}`)
	if !d.OK || *d.Sector != 300 {
		t.Errorf("remain in an ISS: %+v", d)
	}
	d = replay(t, "103d_citadel_wake.jsonl", 1, "login", `{}`)
	if !d.OK || *d.Sector != 117 || d.Planet == nil || *d.Planet != 3 {
		t.Errorf("wake: %+v", d)
	}
}
