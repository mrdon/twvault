package twtext

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// A 1.03d session with credits to spend: buying holds and shields at
// Sol, an autopilot trip to the StarDock, scanners, Genesis torpedoes,
// probes, mines and beacons at the Hardware Emporium, a density scan,
// a Genesis torpedo making a planet, landing on it, leaving fighters
// there, backing out of killing its colonists and of atomic detonators,
// deploying fighters and mines, an ether probe and a holo scan.
func TestHardwareAndPlanet(t *testing.T) {
	got := decodeSession(t, "103d_hardware_planet.jsonl", events.TypeBuy, events.TypeConfirm,
		events.TypePlanet, events.TypeDeploy, events.TypeScan, events.TypeNotice)
	golden(t, "103d_hardware_planet.want", got)
}

// Hostile action from 1.03d sessions: a second trader hitting the
// first's mines and fighters, attacking and destroying her ship, landing
// on her planet, claiming it and leaving colonists, stealing at a port
// and getting busted; taking colonists at Terra; taking and leaving
// products on the planet; the first trader's mail about it all; a
// Federal reward posted on the attacker; attacking Ferrengi fighters
// guarding a sector, for a bounty.
func TestHostile(t *testing.T) {
	var got string
	for _, f := range []string{"103d_combat.jsonl", "103d_mines_attack.jsonl",
		"103d_capture_steal.jsonl", "103d_terra.jsonl", "103d_planet_cargo.jsonl",
		"103d_owner_mail.jsonl", "103d_bounty.jsonl", "103d_fighters_attack.jsonl"} {
		got += decodeSession(t, f, events.TypeConfirm, events.TypeCombat, events.TypePlanet,
			events.TypeNotice)
	}
	golden(t, "103d_hostile.want", got)
}

// Everything else 1.03d's Sol and Emporium sell: fighters at Sol;
// atomic detonators, Corbomite, cloaks, a planet scanner, a psychic
// probe, mine disruptors and a holographic scanner at the Emporium;
// TransWarp drives and photon missiles refused.
func TestMoreGear(t *testing.T) {
	var got string
	for _, f := range []string{"103d_sol_fighters.jsonl", "103d_emporium.jsonl", "103d_emporium_gadgets.jsonl"} {
		got += decodeSession(t, f, events.TypeBuy)
	}
	golden(t, "103d_more_gear.want", got)
}
