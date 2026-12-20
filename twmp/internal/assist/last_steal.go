package assist

import (
	"fmt"

	"github.com/canonical/starlark/starlark"

	"github.com/mrdon/twvault/internal/events"
)

// The helper remembers where the player last stole or robbed, whatever
// came of it. In a game with 2.0's last-steal backport (fixes.LastSteal)
// a steal or rob there again, before thieving anywhere else, is a sure
// bust; the game forgets when the call ends. Stock 1.03d never minds,
// but Sell-steal-move starts at the pair's other port either way: one
// rule is simpler, and costs nothing.

// thieved notes a thievery outcome of the player's own: a steal, a
// rob, a rob the port couldn't cover, or a bust. A bust on docking to
// trade counts too; that port busted the player, so steals there are
// refused anyway.
func (h *helper) thieved(n *events.Notice) {
	switch n.Kind {
	case "stole", "robbed", "rob_failed", "busted":
	default:
		return
	}
	s := h.w.Here
	if n.Sector != nil && *n.Sector != 0 {
		s = *n.Sector
	}
	if s != 0 {
		h.nb.LastSteal, h.stoleNow = s, true
	}
}

// guarded is the sector where a steal or rob is a sure bust because
// the player last thieved there (0: none). Only with the backport, and
// only this call's: the game doesn't keep it past the call.
func (h *helper) guarded() int {
	if !h.opts.LastSteal || !h.stoleNow {
		return 0
	}
	return h.nb.LastSteal
}

// stealRefusal is why a script's steal or rob here would be a sure
// bust, "" if it wouldn't.
func (h *helper) stealRefusal() string {
	switch s := h.w.Here; {
	case h.w.Busted[s]:
		return fmt.Sprintf("Busted at %d before: a sure bust.", s)
	case s != 0 && h.guarded() == s:
		return fmt.Sprintf("Stole at %d last: a sure bust.", s)
	}
	return ""
}

// stoleHere is the arrival warning where the game remembers the last
// steal.
const stoleHere = "stole here last, a steal or rob is a sure bust"

func init() {
	queries["last_steal"] = noArgs("last_steal", func(h *helper) starlark.Value {
		var sector starlark.Value = starlark.None
		if h.nb.LastSteal != 0 {
			sector = starlark.MakeInt(h.nb.LastSteal)
		}
		return record(map[string]starlark.Value{"sector": sector,
			"guarded": starlark.Bool(h.guarded() != 0), "remembered": starlark.Bool(h.opts.LastSteal)})
	})
}
