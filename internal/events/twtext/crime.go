package twtext

import (
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

var (
	// "How many holds of Equipment to swipe? [42]"
	swipeRe = regexp.MustCompile(`^How many holds of (.+?) to swipe\?`)
	// The count typed so far: "How many holds of Organics to swipe?
	// [250] 150".
	typedRe = regexp.MustCompile(`to swipe\? \[[\d,]+\] (\d+)$`)
	// "You start your droids loading the cargo and Success!"
	stoleRe = regexp.MustCompile(`and Success!$`)
	// Robbing: "How many credits do you want to try to embezzle ? (0 to
	// quit)", then "You connect to their control computer to siphon the
	// funds and Success!"
	embezzleRe = regexp.MustCompile(`^How many credits do you want to try to embezzle`)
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
			if n, ok := swiped(prev, t); ok {
				no := notice("stole", l)
				no.Count, no.Product, no.Sector = &n, productName(m[1]), sectorOf(d.sector)
				out = append(out, no)
			}
		}
	}
	if promptMatch(prev, embezzleRe) != nil {
		if l, ok := findLine(t.Text, stoleRe); ok != nil {
			if n, ok := answer(nil, t.Keys); ok {
				no := notice("robbed", l)
				no.Count, no.Sector = &n, sectorOf(d.sector)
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

// swiped is how many holds a steal took: the number the game echoed,
// which is what it read. The prompt drops digits past its field
// unechoed: in stock 1.03d three, but twvault's steal-holds fix once
// cut it to two, so "100" typed stole 10 (measured December 2026,
// testdata/103d_steal_two_digits.jsonl). A count typed before Enter
// shows on the prompt's own line; Enter alone takes the bracketed
// default.
func swiped(prev *events.Turn, t *events.Turn) (int, bool) {
	if ls := lines(t.Text); len(ls) > 0 {
		if n, ok := atoi(strings.TrimSpace(ls[0])); ok {
			return n, true
		}
	}
	if strings.TrimSpace(t.Keys) == "" {
		if m := typedRe.FindStringSubmatch(strings.TrimSpace(prev.Prompt.Line)); m != nil {
			return atoi(m[1])
		}
	}
	return answer(prev, t.Keys)
}
