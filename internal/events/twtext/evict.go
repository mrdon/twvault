package twtext

import (
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// Evicting the traders asleep in a citadel (1.03d registered): V in
// the citadel asks "Are you sure you want to force the other ships to
// blast off?"; yes prints "You watch with a grin as the other ships
// blast off automatically", then "Captain's ships Blasting off:" and
// one captain a line, a blank line ending the list. Each evicted ship
// is then in the sector, where it can be attacked. Captured December
// 2026 (testdata/103d_citadel_evict.jsonl, 103d_invade.jsonl).
const blastOffHead = "Captain's ships Blasting off:"

// evicted returns an evicted notice for each ship the player blasted
// off from the citadel this turn.
func (d *Decoder) evicted(t *events.Turn) []*events.Notice {
	i := strings.Index(t.Text, blastOffHead)
	if i < 0 {
		return nil
	}
	var out []*events.Notice
	for _, l := range strings.Split(t.Text[i+len(blastOffHead):], "\n")[1:] {
		name := strings.TrimSpace(l)
		if name == "" || strings.HasPrefix(name, "Citadel ") {
			break
		}
		n := notice("evicted", blastOffHead+" "+name)
		n.Who = name
		if p := d.planet; p != nil {
			n.Planet, n.Sector, n.Number = p.Name, events.Ptr(p.Sector), d.planetNumber()
		}
		out = append(out, n)
	}
	return out
}
