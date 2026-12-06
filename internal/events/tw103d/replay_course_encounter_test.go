package tw103d

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// Fighters met on an autopilot course (toll, then toll, then
// defensive, each a hop further on the way to 412): once the encounter
// is answered the autopilot asks whether to stop in the sector, and
// attack, pay_toll and retreat say yes, ending at the command prompt.
func TestReplayCourseEncounter(t *testing.T) {
	d := replay(t, "103d_course_encounter.jsonl", 11, "move", `{"sector":412}`)
	if d.OK || d.Reason != events.ReasonBlocked || *d.Sector != 396 {
		t.Errorf("move into fighters: %+v", d)
	}
	if d := replay(t, "103d_course_encounter.jsonl", 14, "attack", `{"fighters":200}`); !d.OK || *d.Sector != 396 {
		t.Errorf("attack: %+v", d)
	}
	if d := replay(t, "103d_course_encounter.jsonl", 20, "pay_toll", `{}`); !d.OK || *d.Sector != 159 {
		t.Errorf("pay_toll: %+v", d)
	}
	if d := replay(t, "103d_course_encounter.jsonl", 26, "retreat", `{}`); !d.OK || *d.Sector != 159 {
		t.Errorf("retreat: %+v", d)
	}
}
