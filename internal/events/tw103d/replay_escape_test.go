package tw103d

import "testing"

// escape from the prompts a helper can be left at, replayed on a
// session that went to each and got out: the move question, the
// computer, a port's buy, the planet list (whose Q needs Enter), a
// planet, its fighters menu (Q echoes, then Enter), a colonists count
// and the corporate menu.
func TestReplayEscape(t *testing.T) {
	for _, start := range []int64{6, 8, 11, 13, 17, 22, 57, 62} {
		d := replay(t, "103d_escape.jsonl", start, "escape", `{}`)
		if !d.OK || d.Sector == nil || *d.Sector != 342 {
			t.Errorf("from seq %d: %+v", start, d)
		}
	}
	// Already at the command prompt: nothing typed.
	if d := replay(t, "103d_escape.jsonl", 5, "escape", `{}`); !d.OK {
		t.Errorf("at command: %+v", d)
	}
}

// Stopped by fighters, escape types nothing: retreating, attacking and
// paying all cost something, and are the player's choice.
func TestEscapeEncounter(t *testing.T) {
	if d := replay(t, "103d_encounter.jsonl", 19, "escape", `{}`); d.OK || d.Reason != "unexpected" {
		t.Errorf("encounter: %+v", d)
	}
}
