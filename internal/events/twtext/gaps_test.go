package twtext

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// Sessions captured from 1.03d for what the earlier captures lacked:
// a course plotted and flown by autopilot; buying from a port, robbing
// its credits, robbing more than it had, and attacking it until it shot
// the ship down; the Galactic Bank; enemy toll fighters stopping the
// ship (retreating, paying, then destroying their owner's ship); the
// owner's mail about the toll; claiming the FedPolice reward;
// destroying a port; and deploying fighters in Federation space.
func TestGaps(t *testing.T) {
	var got string
	for _, c := range []struct {
		file  string
		types []string
	}{
		{"103d_course.jsonl", []string{events.TypeCourse}},
		{"103d_port_crimes.jsonl", []string{events.TypeNotice, events.TypeConfirm, events.TypeCombat}},
		{"103d_bank.jsonl", []string{events.TypeBank, events.TypeNotice}},
		{"103d_encounter.jsonl", []string{events.TypeEncounter, events.TypeNotice, events.TypeCombat}},
		{"103d_toll_mail.jsonl", []string{events.TypeNotice}},
		{"103d_reward.jsonl", []string{events.TypeNotice}},
		{"103d_port_destroyed.jsonl", []string{events.TypeNotice, events.TypeConfirm, events.TypeCombat, events.TypeSector}},
		{"103d_fed_deploy.jsonl", []string{events.TypeNotice, events.TypeDeploy}},
	} {
		got += "# " + c.file + "\n" + decodeSession(t, c.file, c.types...)
	}
	golden(t, "103d_gaps.want", got)
}
