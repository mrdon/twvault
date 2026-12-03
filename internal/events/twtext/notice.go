package twtext

import (
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// noticeRules match lines reporting something that happened to the
// player, live or in their mail (whose body lines start "> "). Their
// text is from the 1.03d program's strings; the ones marked seen were
// checked against captured sessions (testdata).
// TODO: add 3.x's.
var noticeRules = []struct {
	kind string
	re   *regexp.Regexp // groups: who, count, sector, by name
	// more, if set, matches lines just after that belong to the notice,
	// with the same named groups.
	more *regexp.Regexp
}{
	{kind: "busted", re: regexp.MustCompile(`Suddenly you're Busted!`)},
	{kind: "probe_destroyed", re: regexp.MustCompile(`^Your fighters in sector (?P<sector>\d+) destroyed a Sub Space Ether Probe`)},
	{kind: "fighters_destroyed", re: regexp.MustCompile(`^(?P<who>.+?) destroyed (?P<count>[\d,]+) fighters\.`)}, // seen, in mail
	// seen: "Fighter Attack!", the damage, "15 K3-A Fighters destroyed
	// by the attack!". The Ferrengi's is "Ferrengi Fighter Attack!".
	{kind: "attacked", re: regexp.MustCompile(`(?:(?P<who>Ferrengi) )?Fighter Attack!`),
		more: regexp.MustCompile(`^Combat computer reports damages|^(?P<count>[\d,]+) K3-A Fighters destroyed by the attack!`)},
	{kind: "ship_destroyed", re: regexp.MustCompile(`^(?P<who>.+?) destroyed your .+!$`)}, // seen, in mail
	{kind: "ship_destroyed", re: regexp.MustCompile(`You rush to (?:an|your) escape pod and abandon ship`)},
	// seen: the ANSI art ends "TARGET DESTROYED", then the spoils.
	{kind: "destroyed_ship", re: regexp.MustCompile(`TARGET DESTROYED`),
		more: regexp.MustCompile(`^For eliminating |^You find (?P<who>.+)'s credits worth|^You destroyed the ship`)},
	// seen, in mail: "Report Sector 174: Tester2's Merchant Cruiser entered sector."
	{kind: "entered_sector", re: regexp.MustCompile(`^Report Sector (?P<sector>\d+): (?P<who>.+?)'s .+ entered sector\.`)},
	{kind: "entered_sector", re: regexp.MustCompile(`^(?P<who>.+?) warps into the sector\.`)},
	// seen: "An Escape Pod warps out of this sector!"
	{kind: "left_sector", re: regexp.MustCompile(`^(?P<who>.+?) warps out of (?:the|this) sector[.!]`)},
	// seen: "You don't have enough turns left." (moving), "You don't
	// have any turns left." (docking).
	{kind: "no_turns", re: regexp.MustCompile(`^You don't have (?:enough|any) turns left`)},
}

// moreLines is how far after a notice's first line its other lines are
// looked for.
const moreLines = 8

// ParseNotices returns the notices in text.
func ParseNotices(text string) []*events.Notice {
	var out []*events.Notice
	ls := lines(text)
	for i := 0; i < len(ls); i++ {
		l := noticeLine(ls[i])
		for _, r := range noticeRules {
			m := r.re.FindStringSubmatch(l)
			if m == nil {
				continue
			}
			n := &events.Notice{Kind: r.kind, Text: l}
			n.Source = events.SourceText
			fillNotice(n, r.re, m)
			// The lines just after that belong to it; they are used up,
			// so no other rule reads them.
			for j := i + 1; r.more != nil && j < min(len(ls), i+1+moreLines); j++ {
				next := noticeLine(ls[j])
				if mm := r.more.FindStringSubmatch(next); mm != nil {
					n.Text += "\n" + next
					fillNotice(n, r.more, mm)
					ls[j] = ""
				}
			}
			out = append(out, n)
			break
		}
	}
	return out
}

// noticeLine is a line without a mail body's "> ".
func noticeLine(l string) string {
	l = strings.TrimSpace(l)
	if b, ok := strings.CutPrefix(l, ">"); ok {
		l = strings.TrimSpace(b)
	}
	return l
}

// fillNotice sets a notice's fields from re's named groups in m.
func fillNotice(n *events.Notice, re *regexp.Regexp, m []string) {
	for i, name := range re.SubexpNames() {
		if m[i] == "" {
			continue
		}
		switch name {
		case "who":
			n.Who = m[i]
		case "count":
			if c, ok := atoi(m[i]); ok {
				n.Count = &c
			}
		case "sector":
			if c, ok := atoi(m[i]); ok {
				n.Sector = &c
			}
		}
	}
}
