package tw103d

import (
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// Attacking aliens and passing a Federal ship, on sessions captured
// December 2026 (a scratch universe, aliens parked with the trader).

func TestReplayAttackAlien(t *testing.T) {
	// A good alien, named as the sector display shows it (with its
	// title): yes, then yes to "Are you sure?", destroyed.
	d := replay(t, "103d_attack_alien.jsonl", 5, "attack", `{"who":"Ensign Hutho Vuethosh","fighters":300}`)
	if !d.OK || *d.Sector != 58 {
		t.Errorf("attack a good alien: %+v", d)
	}
	// An evil one lives through it and warps out.
	d = replay(t, "103d_attack_alien_flees.jsonl", 6, "attack", `{"who":"Annoyance Chusu Zeixash","fighters":20}`)
	if !d.OK {
		t.Errorf("attack an evil alien: %+v", d)
	}
}

// A good, new alien in FedSpace: Captain Zyrain forbids it.
func TestReplayAttackAlienFedSpace(t *testing.T) {
	d := replay(t, "103d_attack_alien_fedspace.jsonl", 5, "attack", `{"who":"Diwo Woeraz","fighters":20}`)
	if d.OK || d.Reason != events.ReasonRefused || !strings.Contains(d.Error, "Federation space") {
		t.Errorf("attack in FedSpace: %+v", d)
	}
}

// No to two aliens and to the Intrepid ("Attack Captain Zyrain
// (4,875-75,000) (Y/N) [N]?", no ship type): no_target.
func TestReplayAttackPastFederal(t *testing.T) {
	d := replay(t, "103d_attack_decline_federal.jsonl", 6, "attack", `{"who":"Nobody","fighters":20}`)
	if d.OK || d.Reason != events.ReasonNoTarget {
		t.Errorf("attack past a Federal ship: %+v", d)
	}
}
