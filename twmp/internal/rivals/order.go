package rivals

import (
	"encoding/json"
	"time"

	"github.com/mrdon/twvault/internal/events"
)

// Order is the order a universe's n rivals play their days on date, as
// slot indexes: the slots rotated by the date, so over n days each slot
// plays first, second and last equally often. The night restocks the
// ports, and whoever plays first finds them full: in fixed slot order,
// slot 1 ended 30-day seasons of three merchants with 1.46-1.73× slot
// 3's money. A rotation (not a shuffle) keeps every slot's share exact
// over each n days, and the date (not a counter) makes it the same for
// catch-up and the seasons.
func Order(n int, date time.Time) []int {
	if n <= 0 {
		return nil
	}
	y, m, d := date.Date()
	days := time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400
	start := int(days % int64(n))
	out := make([]int, n)
	for k := range out {
		out[k] = (start + k) % n
	}
	return out
}

// ledger counts what the day cost the rival that it never chose to
// spend: the login tax and the tolls it paid, from the notices the game
// showed it. For reports; nothing decides by it.
type ledger struct {
	Taxed, Tolls int64
}

func (l *ledger) apply(typ string, line []byte) {
	if typ != events.TypeNotice {
		return
	}
	var n events.Notice
	if json.Unmarshal(line, &n) != nil || n.Count == nil {
		return
	}
	switch n.Kind {
	case "taxed":
		l.Taxed += int64(*n.Count)
	case "toll_paid":
		l.Tolls += int64(*n.Count)
	}
}
