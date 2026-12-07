package assist

import (
	"fmt"

	"github.com/mrdon/twvault/internal/events"
)

// harmed says how a notice hurt the ship, "" if it didn't. Moving into
// mines or offensive fighters happens at once and the move succeeds
// (docs/events.md), so these notices are the only sign.
func harmed(n *events.Notice) string {
	in := ""
	if n.Sector != nil {
		in = fmt.Sprintf(" in %d", *n.Sector)
	}
	count := 0
	if n.Count != nil {
		count = *n.Count
	}
	switch n.Kind {
	case "mine_hit":
		return fmt.Sprintf("Stopped: hit %s%s.", plural(count, "mine"), in)
	case "attacked":
		return fmt.Sprintf("Stopped: fighters%s, lost %s.", in, plural(count, "fighter"))
	case "quasar_blast":
		return fmt.Sprintf("Stopped: quasar cannon%s, lost %s.", in, plural(count, "fighter"))
	case "fighters_destroyed":
		if n.Sector == nil && n.Planet == "" { // the ship's own
			who := n.Who
			if who == "" {
				who = "someone"
			}
			return fmt.Sprintf("Stopped: %s killed %s.", who, plural(count, "fighter"))
		}
	}
	return ""
}
