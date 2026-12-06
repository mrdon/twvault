package twtext

import (
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

var (
	// The standoff when fighters stop the ship (1.03d): "Your fighters:
	// 1000 vs. theirs: 100", then "Option? (A,D,I,R,P,?):?".
	standoffRe = regexp.MustCompile(`^Your fighters: ([\d,]+) vs\. theirs: ([\d,]+)`)
	optionRe   = regexp.MustCompile(`^Option\? \(A,D,I,R`)
	// A Ferrengi hailing the ship as it arrives: "Lower your shields and
	// prepare to be boarded.", the same fighters line, then this.
	hailRe = regexp.MustCompile(`^Choose your action, Captain : \(F\)lee`)
	// "Greetings HooMan!  This is Daimohn Puffiv Deamshiav commanding
	// the\nAthuim Jerichev.  Lower your shields...": wrapped anywhere.
	hailFromRe  = regexp.MustCompile(`This is Daimohn (.+?) commanding the (.+?)\. Lower your shields`)
	tollAskRe   = regexp.MustCompile(`^These fighters will let you pass for a toll of ([\d,]+) credits\.`)
	payItRe     = regexp.MustCompile(`^Do you want to pay it\?`)
	noCreditsRe = regexp.MustCompile(`^You do not have enough credits`)

	// The FedPolice: "Do you mean BOB?", then "Well, I guess you're
	// right!  Here's your reward of 50,000 credits!"
	claimWhoRe = regexp.MustCompile(`^Do you mean (.+)\?$`)
	rewardPaid = regexp.MustCompile(`Here's your reward of ([\d,]+) credits!`)

	// The Galactic Bank.
	depositedRe = regexp.MustCompile(`^([\d,]+) credits have been deposited in your account\.`)
	withdrawnRe = regexp.MustCompile(`^([\d,]+) credits have been withdrawn from your account\.`)
	balanceRe   = regexp.MustCompile(`^You have ([\d,]+) credits in your account\.`)
)

// encounter returns the encounter event when t's prompt is the standoff
// with fighters (or the question whether to pay their toll), and the
// toll_paid notice when the player paid it.
func (d *Decoder) encounter(t *events.Turn, prev *events.Turn) (*events.Encounter, *events.Notice) {
	var paid *events.Notice
	if e := d.standoff; e != nil && promptMatch(prev, payItRe) != nil &&
		strings.EqualFold(strings.TrimSpace(t.Keys), "y") {
		if l, _ := findLine(t.Text, noCreditsRe); l == "" && e.Toll != nil {
			paid = notice("toll_paid", "")
			paid.Sector, paid.Who, paid.Count = e.Sector, e.Who, events.Ptr(*e.Toll)
			if l, _ := findLine(prev.Text, tollAskRe); l != "" {
				paid.Text = l
			}
		}
	}
	d.noteLanding(t, prev)
	if e := d.planetGuard(t, prev); e != nil {
		return e, paid
	}
	line := strings.TrimSpace(t.Prompt.Line)
	switch {
	case optionRe.MatchString(line):
		e := &events.Encounter{Sector: sectorOf(d.sector)}
		e.Source = events.SourceText
		if s := d.sector; s != nil && s.Fighters != nil && s.Fighters.Owner != "yours" {
			e.Who, e.Mode = s.Fighters.Owner, s.Fighters.Mode
			e.Fighters = events.Ptr(s.Fighters.Count)
		}
		if _, m := lastLine(t.Text, standoffRe); m != nil {
			own, _ := atoi(m[1])
			theirs, _ := atoi(m[2])
			e.Own, e.Fighters = &own, &theirs
		}
		d.standoff = e
		return e, paid
	case hailRe.MatchString(line):
		e := &events.Encounter{Sector: sectorOf(d.sector), Kind: "ship"}
		e.Source = events.SourceText
		if s := d.sector; s != nil {
			// The hailing ship is the one non-player trader shown; with
			// several the game doesn't say which, so name none.
			var them []events.Trader
			for _, tr := range s.Traders {
				if tr.Kind != "" && tr.Kind != "federal" {
					them = append(them, tr)
				}
			}
			if len(them) == 1 {
				e.Who, e.Ship, e.ShipType = them[0].Name, them[0].Ship, them[0].ShipType
			}
		}
		// The hail names its captain and ship, even one that warped in
		// after the sector was shown.
		if m := hailFromRe.FindStringSubmatch(strings.Join(strings.Fields(t.Text), " ")); m != nil && m[1] != e.Who {
			e.Who, e.Ship, e.ShipType = m[1], m[2], ""
		}
		if _, m := lastLine(t.Text, standoffRe); m != nil {
			own, _ := atoi(m[1])
			theirs, _ := atoi(m[2])
			e.Own, e.Fighters = &own, &theirs
		}
		d.hail = e
		return e, paid
	case payItRe.MatchString(line) && d.standoff != nil:
		if _, m := findLine(t.Text, tollAskRe); m != nil {
			n, _ := atoi(m[1])
			e := *d.standoff
			e.Toll = &n
			d.standoff = &e
			return &e, paid
		}
	}
	return nil, paid
}

// lastLine returns re's match on the last line of text it matches.
func lastLine(text string, re *regexp.Regexp) (string, []string) {
	ls := lines(text)
	for i := len(ls) - 1; i >= 0; i-- {
		l := strings.TrimSpace(ls[i])
		if m := re.FindStringSubmatch(l); m != nil {
			return l, m
		}
	}
	return "", nil
}

// reward returns the reward_claimed notice in t.
func (d *Decoder) reward(t *events.Turn) *events.Notice {
	if m := claimWhoRe.FindStringSubmatch(strings.TrimSpace(t.Prompt.Line)); m != nil {
		d.claim = m[1]
	}
	l, m := findLine(t.Text, rewardPaid)
	if m == nil {
		return nil
	}
	n := notice("reward_claimed", l)
	n.Who = d.claim
	if c, ok := atoi(m[1]); ok {
		n.Count = &c
	}
	d.claim = ""
	return n
}

// ParseBank returns the Galactic Bank events in text.
func ParseBank(text string) []*events.Bank {
	var out []*events.Bank
	for _, l := range lines(text) {
		l = strings.TrimSpace(l)
		var b *events.Bank
		for _, r := range []struct {
			action string
			re     *regexp.Regexp
		}{{"deposit", depositedRe}, {"withdraw", withdrawnRe}, {"balance", balanceRe}} {
			if m := r.re.FindStringSubmatch(l); m != nil {
				n, _ := atoi(m[1])
				b = &events.Bank{Action: r.action}
				if r.action == "balance" {
					b.Balance = events.Ptr(int64(n))
				} else {
					b.Amount = events.Ptr(int64(n))
				}
			}
		}
		if b != nil {
			b.Source = events.SourceText
			out = append(out, b)
		}
	}
	return out
}
