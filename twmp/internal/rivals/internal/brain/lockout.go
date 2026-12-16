package brain

import (
	"errors"
	"fmt"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
)

// lockedOut says whether err is the game keeping the trader out after
// its ship was destroyed (docs/events.md, `locked_out`), and for how
// long, as the game's notice said ("1 day", "2 days").
func lockedOut(r *agent.Rival, err error) (string, bool) {
	var f *agent.Failed
	if !errors.As(err, &f) || f.Done.Reason != events.ReasonLockedOut {
		return "", false
	}
	for i := len(r.W.Notices) - 1; i >= 0; i-- {
		if n := r.W.Notices[i]; n.Kind == "locked_out" && n.Count != nil {
			if *n.Count == 1 {
				return "1 day", true
			}
			return fmt.Sprintf("%d days", *n.Count), true
		}
	}
	return "a day or more", true
}
