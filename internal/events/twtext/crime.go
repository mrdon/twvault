package twtext

import (
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

var (
	// "How many holds of Equipment to swipe? [42]"
	swipeRe = regexp.MustCompile(`^How many holds of (.+?) to swipe\?`)
	// "You start your droids loading the cargo and Success!"
	stoleRe = regexp.MustCompile(`and Success!$`)
	// At the FedPolice: "Good choice, Bob is one bad character!", then
	// "How much reward do you want to offer? (You have 180,000)".
	wantedRe = regexp.MustCompile(`^"Good choice, (.+?) is one bad character!"`)
	rewardRe = regexp.MustCompile(`^How much reward do you want to offer\?`)
	nobleRe  = regexp.MustCompile(`^For this noble act`)
)

// crimes returns notices for stealing from a port and posting Federal
// rewards in t.
func (d *Decoder) crimes(t *events.Turn, prev *events.Turn) []*events.Notice {
	var out []*events.Notice
	if m := promptMatch(prev, swipeRe); m != nil {
		if l, ok := findLine(t.Text, stoleRe); ok != nil {
			if n, ok := answer(prev, t.Keys); ok {
				no := notice("stole", l)
				no.Count, no.Product, no.Sector = &n, productName(m[1]), sectorOf(d.sector)
				out = append(out, no)
			}
		}
	}
	if _, m := findLine(t.Text, wantedRe); m != nil {
		d.wanted = m[1]
	}
	if promptMatch(prev, rewardRe) != nil && d.wanted != "" {
		if l, m := findLine(t.Text, nobleRe); m != nil {
			if n, ok := answer(nil, t.Keys); ok {
				no := notice("bounty_posted", strings.TrimSpace(l))
				no.Who, no.Count = d.wanted, &n
				out = append(out, no)
			}
		}
		d.wanted = ""
	}
	return out
}
