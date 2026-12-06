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
// paying all cost something, and are the player's choice. It ends
// blocked, as the move that met them did.
func TestEscapeEncounter(t *testing.T) {
	if d := replay(t, "103d_encounter.jsonl", 19, "escape", `{}`); d.OK || d.Reason != "blocked" || *d.Sector != 501 {
		t.Errorf("encounter: %+v", d)
	}
	// A planet's fighters stop the landing: escape typed q, Enter and 0
	// there for 40 turns in this session; none leaves.
	if d := replay(t, "103d_invade.jsonl", 89, "escape", `{}`); d.OK || d.Reason != "blocked" || *d.Sector != 500 {
		t.Errorf("planet's fighters: %+v", d)
	}
}
