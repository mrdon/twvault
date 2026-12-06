package tw103d

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// Prompts that left rivals stuck in 30-day seasons, captured on the
// emulator (December 2026) with the fighters and mines set up by hand.

// Retreating on a course out of a dead end (981, whose only warp is
// 346): the game avoids 346 from now on, plots the course again from
// 981, finds none and offers to clear the avoids. The retreat says no
// and ends at the command prompt in 981.
func TestReplayRetreatClearAvoids(t *testing.T) {
	d := replay(t, "103d_retreat_avoids.jsonl", 15, "retreat", `{}`)
	if !d.OK || *d.Sector != 981 {
		t.Errorf("retreat: %+v", d)
	}
}

// Waking in a citadel in 529 after another trader left toll fighters
// there overnight: lifting off meets them, as a move would.
func TestReplayLiftoffIntoFighters(t *testing.T) {
	d := replay(t, "103d_liftoff_fighters.jsonl", 5, "liftoff", `{}`)
	if d.OK || d.Reason != events.ReasonBlocked || *d.Sector != 529 {
		t.Errorf("liftoff: %+v", d)
	}
}

// A holo scan from 981 shows others' mines in 346 next door, and the
// game asks whether to avoid 346: yes, as moving in answers it.
func TestReplayHoloScanMines(t *testing.T) {
	d := replay(t, "103d_holo_mines.jsonl", 12, "scan", `{"kind":"holo"}`)
	if !d.OK {
		t.Errorf("scan: %+v", d)
	}
}

// An escape pod with two shield points left retreats from toll
// fighters it cannot pay: it is destroyed, and the game goes back to
// the BBS. The retreat ends exited, not at an unknown prompt.
func TestReplayPodKilledRetreating(t *testing.T) {
	d := replay(t, "103d_pod_killed.jsonl", 52, "retreat", `{}`)
	if d.OK || d.Reason != events.ReasonExited {
		t.Errorf("retreat: %+v", d)
	}
}

// A course to 1 stopped at a toll in 346, then next-door moves paying
// tolls in 255 and 65: asked for 1 again, 1.03d engages its old course
// without plotting one, and the autopilot would ask "Stop in this
// sector" for ever. The move declines it, plots afresh and arrives.
func TestReplayStaleCourse(t *testing.T) {
	d := replay(t, "103d_stale_course.jsonl", 25, "move", `{"sector":1}`)
	if !d.OK || *d.Sector != 1 {
		t.Errorf("move: %+v", d)
	}
}
