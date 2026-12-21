package twtext

import "regexp"

// Notices of the StarDock's two ways to move alignment (1.03d): the
// Tavern's grimy trader selling the Underground's password, the
// Underground's door, and the line both bounty desks print. Text from
// the program's strings, seen on the emulator in December 2026
// (testdata/103d_underground.jsonl).
func init() {
	type rule = struct {
		kind string
		re   *regexp.Regexp
		more *regexp.Regexp
	}
	noticeRules = append(noticeRules,
		// seen: `The password today is "BEWARE THE JAWS THAT BITE!"`,
		// asked about UNDERGROUND and paid.
		rule{kind: "underground_password", re: regexp.MustCompile(`^The password today is "(?P<password>.*)"$`)},
		// seen: a wrong password at the Underground's door. The game's
		// strings escalate on each wrong try: threats, then a beating
		// that takes every credit aboard, then death.
		rule{kind: "underground_turned_away", re: regexp.MustCompile(`^"Get lost scum, or I'll murderize ya!"|^"You again\?  Ain't ya got no sense\?|^"You've about pushed me too far!|^"ARGH |^You see stars as the Corelian punches|^A gang of thugs beat the tar out of you|^"I can't believe you came back!`)},
		// seen: alignment 200 or more (193 was let in).
		rule{kind: "underground_barred", re: regexp.MustCompile(`^"We don't want your kind in here!"`)},
		// seen: "For this noble act your alignment went up by 30
		// point(s).", "For this malevolent act your alignment went down
		// by 80 point(s).", the login's "and your alignment went up by 1
		// point(s)." and the tax's. count is signed: down is negative.
		rule{kind: "alignment_changed", re: regexp.MustCompile(`your alignment went (?:up|(?P<down>down)) by (?P<count>[\d,]+) point`)},
	)
}
