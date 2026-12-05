package tw103d

import (
	"strings"
	"testing"
)

// Citadels, their treasury, the Federal commission and the TransWarp
// drive, replayed on sessions a rival played on the emulator (December
// 2026 probes): the captures are what the actions typed.

func TestReplayCommission(t *testing.T) {
	if d := replay(t, "103d_commission.jsonl", 15, "commission", `{}`); !d.OK {
		t.Errorf("commission: %+v", d)
	}
}

func TestReplayBuildCitadel(t *testing.T) {
	if d := replay(t, "103d_citadel_build.jsonl", 12, "build_citadel", `{}`); !d.OK {
		t.Errorf("build: %+v", d)
	}
	d := replay(t, "103d_citadel_build.jsonl", 14, "build_citadel", `{}`)
	if d.OK || d.Error != "Be patient, your Citadel is not yet finished" {
		t.Errorf("building: %+v", d)
	}
	// From inside the level 1 citadel: the next level wants equipment.
	d = replay(t, "103d_citadel.jsonl", 27, "build_citadel", `{}`)
	if d.OK || d.Error != "You need 250 units of Equipment." {
		t.Errorf("level 2: %+v", d)
	}
	// No citadel, nothing on the planet.
	d = replay(t, "103d_citadel_none.jsonl", 20, "build_citadel", `{}`)
	if d.OK || !strings.HasPrefix(d.Error, "You need 500,000 Colonists") {
		t.Errorf("none: %+v", d)
	}
}

func TestReplayTreasury(t *testing.T) {
	for _, c := range []struct {
		start int64
		args  string
		ok    bool
		err   string
	}{
		{12, `{"deposit":500000}`, true, ""},
		{17, `{"withdraw":1000}`, true, ""},
		{22, `{"withdraw":99999999}`, false, "There isn't that much in the Treasury."},
		{97, `{"withdraw":"all"}`, true, ""},
		{102, `{"deposit":"all"}`, true, ""},
	} {
		d := replay(t, "103d_citadel.jsonl", c.start, "treasury", c.args)
		if d.OK != c.ok || d.Error != c.err {
			t.Errorf("%s: %+v", c.args, d)
		}
	}
	d := replay(t, "103d_citadel_none.jsonl", 18, "treasury", `{"deposit":1000}`)
	if d.OK || d.Error != "no citadel on this planet" {
		t.Errorf("no citadel: %+v", d)
	}
}

// An Imperial StarShip with a TransWarp drive: a plain move declines
// the drive, a transwarp move jumps to its own fighters (3 fuel ore a
// hop) and stops when the fuel falls short.
func TestReplayTransWarp(t *testing.T) {
	d := replay(t, "103d_citadel.jsonl", 78, "move", `{"sector":1}`)
	if !d.OK || *d.Sector != 1 {
		t.Errorf("autopilot: %+v", d)
	}
	d = replay(t, "103d_citadel.jsonl", 82, "move", `{"sector":230,"transwarp":true}`)
	if !d.OK || *d.Sector != 230 {
		t.Errorf("jump: %+v", d)
	}
	d = replay(t, "103d_citadel.jsonl", 87, "move", `{"sector":995,"transwarp":true}`)
	if d.OK || !strings.Contains(d.Error, "not have enough Fuel Ore") {
		t.Errorf("no fuel: %+v", d)
	}
}

// A jump to a sector without the player's fighters would be blind: no.
func TestReplayTransWarpBlind(t *testing.T) {
	d := replay(t, "103d_transwarp_blind.jsonl", 63, "move", `{"sector":995,"transwarp":true}`)
	if d.OK || d.Reason != "refused" || *d.Sector != 230 {
		t.Errorf("blind: %+v", d)
	}
}

// The land prompt's registry gives each planet's number and name (from
// 103d_colonize.jsonl), so a planet just made can be picked by name.
func TestRegistryNames(t *testing.T) {
	text := "Registry# and Planet Name                    Citadel RLvl Fighters QCanRLvl Cls\n" +
		"-------------------------------------------------------------------------------\n" +
		"    <  3> Colony                               None    0%       0    None    M\n" +
		"          Owned by: Tester\n" +
		"    < 12> Oro Prime                            None    0%       0    None    M\n"
	ns := registryRe.FindAllStringSubmatch(text, -1)
	if len(ns) != 2 || ns[0][1] != "3" || ns[0][2] != "Colony" || ns[1][1] != "12" || ns[1][2] != "Oro Prime" {
		t.Errorf("registry: %q", ns)
	}
	// Rows one after another, as 1.03d lists another trader's planets
	// (103d_planet_claim.jsonl): each is found.
	text = "Registry# and Planet Name                    \n" +
		"-----------------------------------------------\n" +
		"    <  3> Zed Home                           \n" +
		"    <  4> Zed Fort                           \n" +
		"    <  5> Zed Field                          \n" +
		"    <  6> Zed Ruin                           \n"
	ns = registryRe.FindAllStringSubmatch(text, -1)
	if len(ns) != 4 || ns[1][1] != "4" || ns[1][2] != "Zed Fort" || ns[3][2] != "Zed Ruin" {
		t.Errorf("rows: %q", ns)
	}
}

// The TransWarp drive at the Emporium, a gadget like the planet
// scanner: one, installed in the Imperial StarShip just bought.
func TestReplayBuyTransWarp(t *testing.T) {
	d := replay(t, "103d_citadel.jsonl", 45, "buy", `{"items":{"transwarp":1}}`)
	if !d.OK || len(d.Bought) != 1 || d.Bought[0].Item != "transwarp" || d.Bought[0].Price == nil || *d.Bought[0].Price != 50000 {
		t.Errorf("transwarp: %+v", d)
	}
}
