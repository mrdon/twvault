package assist

import (
	"errors"

	"github.com/canonical/starlark/starlark"

	"github.com/mrdon/twvault/internal/events"
)

// The StarDock's alignment errands: the helper remembers the
// Underground's password in the game's notebook when the grimy trader
// tells it (a script's underground_password, or the player at the
// keyboard), forgets it when the door turns it away (a wrong guess
// there is dangerous: the bouncer's later answers are a beating and
// death), and moves the alignment it knows by what the game says each
// act cost, so a script's loop toward -100 or +500 sees it change
// without asking for the info display.

// underground notes what a notice says of the password and alignment.
func (h *helper) underground(n *events.Notice) {
	switch n.Kind {
	case "underground_password":
		if n.Password != "" {
			h.nb.UGPassword = n.Password
		}
	case "underground_turned_away":
		h.nb.UGPassword = ""
	case "alignment_changed":
		if n.Count == nil {
			return
		}
		for _, a := range []**int{&h.self.Status.Alignment, &h.w.Status.Alignment} {
			if *a != nil {
				v := **a + *n.Count
				*a = &v
			}
		}
	}
}

// withPassword gives a script's underground_bounty the remembered
// password when it names none.
func (h *helper) withPassword(p *pending) error {
	if pw, _ := p.s.args["password"].(string); pw != "" {
		return nil
	}
	if h.nb.UGPassword == "" {
		return errors.New("underground_bounty: no Underground password known in this game: call underground_password() at the StarDock first")
	}
	p.s.args["password"] = h.nb.UGPassword
	return nil
}

func init() {
	queries["underground_known"] = noArgs("underground_known", func(h *helper) starlark.Value {
		return starlark.Bool(h.nb.UGPassword != "")
	})
}
