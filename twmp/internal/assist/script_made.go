package assist

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// lasting keeps what an action the script sent did that outlasts the
// run (a planet made or destroyed), from its done: the run's ending
// note says it whatever ends the run, so a script that makes a planet
// and then fails a move doesn't leave the player, or Bridge's answerer,
// thinking no planet was made.
func (e *scriptErrand) lasting(s step, d *events.Done, here int) {
	if d == nil || !d.OK {
		return
	}
	at := here
	if d.Sector != nil {
		at = *d.Sector
	}
	switch s.action {
	case "genesis":
		name, _ := s.args["name"].(string)
		e.made = append(e.made, fmt.Sprintf("Made planet %s in sector %d.", name, at))
	case "destroy_planet":
		// Planet busting makes one and blows it up: nothing lasts.
		in := fmt.Sprintf(" in sector %d.", at)
		for i := len(e.made) - 1; i >= 0; i-- {
			if strings.HasPrefix(e.made[i], "Made planet ") && strings.HasSuffix(e.made[i], in) {
				e.made = slices.Delete(e.made, i, i+1)
				return
			}
		}
		e.made = append(e.made, "Destroyed a planet"+in)
	}
}

// madeNote is what the run made, to follow note (" Made planet X in
// sector 21."); what note already says is left out.
func (e *scriptErrand) madeNote(note string) string {
	var b strings.Builder
	for _, m := range e.made {
		if !strings.Contains(note, m) {
			b.WriteString(" " + m)
		}
	}
	return b.String()
}
