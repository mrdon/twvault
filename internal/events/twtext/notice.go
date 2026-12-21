package twtext

import (
	"regexp"
	"slices"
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
	// seen, in mail from The Federation at login, after the night's
	// maintenance swept the space lanes: "We destroyed your 1 fighters
	// in sector 396." then "DO NOT deploy fighters on the major Space
	// Lanes!". Mines read "We destroyed your Corp's 5 mines in sector
	// 396." (the program's strings; not seen yet).
	{kind: "lane_cleared", re: regexp.MustCompile(`^We destroyed your (?:Corp's )?(?P<count>[\d,]+) (?P<product>fighters|mines) in sector (?P<sector>\d+)`)},
	// seen: the launch, then the wave's length in the sector.
	{kind: "photon_fired", re: regexp.MustCompile(`^Photon Missile launched into sector (?P<sector>\d+)`),
		more: regexp.MustCompile(`^Photon Wave Duration : (?P<count>[\d,]+) seconds`)},
	{kind: "probe_destroyed", re: regexp.MustCompile(`^Your fighters in sector (?P<sector>\d+) destroyed a Sub Space Ether Probe`)},
	// seen, in mail: "Bob destroyed 1049 fighters.", "Bob destroyed 100
	// shield points and 117 fighters.", and for fighters guarding a
	// sector "Bob destroyed 15 of your fighters in sector 21".
	// seen, in an owner's mail after its planet was invaded
	// (testdata/103d_invade_owner.jsonl): each round against the
	// planet's fighters, its shields, the cannon's shots, the fighters
	// that attacked the lander (military reaction), the invasion.
	{kind: "fighters_destroyed", re: regexp.MustCompile(`^(?P<who>.+?) destroyed (?P<count>[\d,]+) of your fighters on planet (?P<planet>.+)$`)},
	{kind: "shields_destroyed", re: regexp.MustCompile(`^(?P<who>.+?) destroyed (?P<count>[\d,]+) of your Planetary Shields on planet (?P<planet>.+)$`)},
	{kind: "fighters_lost", re: regexp.MustCompile(`^Your fighters on planet (?P<planet>.+?) lost (?P<count>[\d,]+) attacking (?P<who>.+)$`)},
	{kind: "cannon_fired", re: regexp.MustCompile(`^Quasar Cannon on (?P<planet>.+?) blasted (?P<who>.+?) for (?P<count>[\d,]+) points`)},
	{kind: "planet_invaded", re: regexp.MustCompile(`^(?P<who>.+?) invaded and captured (?P<planet>.+)$`)},
	{kind: "fighters_destroyed", re: regexp.MustCompile(`^(?P<who>.+?) destroyed (?:[\d,]+ shield points and )?(?P<count>[\d,]+) (?:of your )?fighters(?:\.| in sector (?P<sector>\d+))`)},
	// seen: "Fighter Attack!", the damage, "15 K3-A Fighters destroyed
	// by the attack!". The Ferrengi's is "Ferrengi Fighter Attack!".
	{kind: "attacked", re: regexp.MustCompile(`(?:(?P<who>Ferrengi) )?Fighter Attack!`),
		more: regexp.MustCompile(`^Combat computer reports damages|^(?P<count>[\d,]+) K3-A Fighters destroyed by the attack!`)},
	{kind: "ship_destroyed", re: regexp.MustCompile(`^(?P<who>.+?) destroyed your .+!$`)}, // seen, in mail
	// seen: the game then avoids the sector the ship died in, "Sector
	// 986 will now be avoided in future navigation calculations.": the
	// sector the pod lands in is displayed next, so this line is the
	// only place the wreck's sector shows.
	{kind: "ship_destroyed", re: regexp.MustCompile(`You rush to (?:an|your) escape pod and abandon ship`),
		more: regexp.MustCompile(`^Sector (?P<sector>\d+) will now be avoided in future navigation`)},
	// seen: the escape pod destroyed (mines, or a retreat from fighters
	// with no shields left): the trader starts over tomorrow, and the
	// game goes back to the BBS. No sector or attacker is named.
	{kind: "ship_destroyed", re: regexp.MustCompile(`^Your \*\*\* Escape Pod \*\*\* has been destroyed!`)},
	// seen, at login the day a trader died (1.03d's LastOn is moved on a
	// day per death, two for a self-destruct): the game retells the death
	// and exits (testdata/103d_locked_out.jsonl).
	{kind: "locked_out", re: regexp.MustCompile(`^You must wait for (?P<count>[\d,]+) day\(s\) to get back in`)},
	// seen: the ANSI art ends "TARGET DESTROYED", then the spoils: "You
	// find Alice's credits worth 647,539!".
	{kind: "destroyed_ship", re: regexp.MustCompile(`TARGET DESTROYED`),
		more: regexp.MustCompile(`^For eliminating |^You find (?P<who>.+)'s credits worth (?P<count>[\d,]+)|^You destroyed the ship`)},
	// seen, in mail: "Report Sector 174: Tester2's Merchant Cruiser entered sector."
	{kind: "entered_sector", re: regexp.MustCompile(`^Report Sector (?P<sector>\d+): (?P<who>.+?)'s .+ entered sector\.`)},
	{kind: "entered_sector", re: regexp.MustCompile(`^(?P<who>.+?) warps into the sector\.`)},
	// seen: "An Escape Pod warps out of this sector!"
	{kind: "left_sector", re: regexp.MustCompile(`^(?P<who>.+?) warps out of (?:the|this) sector[.!]`)},
	// seen: "You don't have enough turns left." (moving), "You don't
	// have any turns left." (docking).
	{kind: "no_turns", re: regexp.MustCompile(`^You don't have (?:enough|any) turns left`)},
	// seen: "████ 5 space mine(s) detonate near you!", the damage, "66
	// K3-A Fighters destroyed by the blast!"
	{kind: "mine_hit", re: regexp.MustCompile(`(?P<count>[\d,]+) space mine\(s\) detonate near you!`),
		more: regexp.MustCompile(`^The console reports damages|^[\d,]+ K3-A Fighters destroyed by the blast!`)},
	// seen, in mail, for the owner of the mines and fighters.
	{kind: "mines_detonated", re: regexp.MustCompile(`^Your mines in (?P<sector>\d+) did (?P<count>[\d,]+) damage to (?P<who>.+)$`)},
	{kind: "fighters_lost", re: regexp.MustCompile(`^Your fighters in sector (?P<sector>\d+) lost (?P<count>[\d,]+) attacking (?P<who>.+)$`)},
	// seen, destroying Ferrengi fighters.
	{kind: "bounty_received", re: regexp.MustCompile(`^\(?You just received (?P<count>[\d,]+) Bounty Credits`)},
	{kind: "escape_pod", re: regexp.MustCompile(`^You fled in your Escape Pod to sector (?P<sector>\d+)`)},
	// seen: robbing more than a port has; nothing happens.
	{kind: "rob_failed", re: regexp.MustCompile(`^There aren't that many credits in their account!`)},
	// seen, at login: "Tax time! You are being taxed 100,000 credits (10%)".
	{kind: "taxed", re: regexp.MustCompile(`^Tax time! You are being taxed (?P<count>[\d,]+) credits`)},
	// seen: the port's name and sector come from the sector display.
	{kind: "port_destroyed", re: regexp.MustCompile(`^You destroyed the Star Port!`)},
	// seen: the last of a planet's fighters destroyed, the player lands
	// (testdata/103d_invade.jsonl).
	{kind: "invaded_planet", re: regexp.MustCompile(`^You destroyed all the fighters, the planet is cleared to invade!`)},
	// seen: a planet's quasar cannon firing on the ship as it enters the
	// sector or lands.
	{kind: "quasar_blast", re: regexp.MustCompile(`^Quasar Blast!`),
		more: regexp.MustCompile(`^The console reports damages of [\d,]+ battle points!|^(?P<count>[\d,]+) K3-A Fighters destroyed by the blast!`)},
	// seen: a port firing back at its attacker, "Incoming laser barrage
	// from Natoko", "The laser blasts rock your ship!", the damage, "196
	// K3-A Fighters destroyed by the blast!"
	{kind: "attacked", re: regexp.MustCompile(`^Incoming laser barrage from (?P<who>.+)$`),
		more: regexp.MustCompile(`^The laser blasts rock your ship|^The console reports damages|^(?P<count>[\d,]+) K3-A Fighters destroyed by the blast!`)},
	// seen: "<Retreat>", this, "You have 999 fighter(s) left."
	{kind: "retreated", re: regexp.MustCompile(`^Your fighters make a valiant attempt to stall the oncoming horde`),
		more: regexp.MustCompile(`^You have (?P<count>[\d,]+) fighter\(s\) left`)},
	// seen: deploying fighters in sectors 1-10. 1.03d skips the mode
	// question, the fighters are lost, and the Intrepid takes 10% of the
	// ship's fighters and holds (MENUFILE.TXT's KENTMAD section).
	{kind: "fed_attacked", re: regexp.MustCompile(`as your fighters deploy within Federation space`)},
	// seen, in mail, for the owner of toll fighters.
	{kind: "toll_received", re: regexp.MustCompile(`^(?P<who>.+?) paid the toll of (?P<count>[\d,]+) credits to your fighters in sector (?P<sector>\d+)`)},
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
	return retold(out)
}

// retold drops the deaths a lock-out retells ("You destroyed your own
// ship!", "The Ferrengi destroyed your ship!"): already reported when
// they happened, they are not a ship lost now.
func retold(ns []*events.Notice) []*events.Notice {
	if !slices.ContainsFunc(ns, func(n *events.Notice) bool { return n.Kind == "locked_out" }) {
		return ns
	}
	return slices.DeleteFunc(ns, func(n *events.Notice) bool { return n.Kind == "ship_destroyed" })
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
		case "product":
			n.Product = productName(m[i])
		case "planet":
			n.Planet = strings.TrimSpace(m[i])
		case "password":
			n.Password = m[i]
		}
	}
	// "your alignment went down by 80 point(s)": a loss.
	if i := re.SubexpIndex("down"); i > 0 && m[i] != "" && n.Count != nil {
		c := -*n.Count
		n.Count = &c
	}
}
