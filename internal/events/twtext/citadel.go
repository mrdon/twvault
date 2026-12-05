package twtext

import (
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// Citadels (1.03d registered). Under the planet display's table:
//
//	Planet has a level 1 Citadel, treasury contains 21,216 credits.
//	Combat Control Computer under construction, 3 day(s) till complete.
//
// and, before the first level is done, only "Citadel under
// construction, 4 day(s) till complete."
var (
	citadelLevelRe = regexp.MustCompile(`^Planet has a level (\d+) Citadel, treasury contains ([\d,]+) credits\.`)
	underWayRe     = regexp.MustCompile(`^(.+?) under construction, (\d+) day\(s\) till complete\.`)
	// "Thanks to the miracles of modern technology, your\nCitadel will
	// be completed in 4 days!": a build begun.
	buildBegunRe = regexp.MustCompile(`your\s+(.+?) will be completed in (\d+) days!`)
	// In the citadel: "Citadel treasury contains 608,326 credits." at
	// each prompt, and "You have 2,335,153 credits, and the Treasury
	// has 0" with "How much to transfer?" and after a transfer.
	treasuryRe = regexp.MustCompile(`(?m)^Citadel treasury contains ([\d,]+) credits\.`)
	transferRe = regexp.MustCompile(`(?m)^You have ([\d,]+) credits, and the Treasury has ([\d,]+)`)

	// The armed levels' lines under the citadel's (registered 1.03d,
	// December 2026 probes):
	//
	//	Military reaction=100%, QCannon power=30%, AtmosLvl=50%, SectLvl=50%
	//	      -=-=-=-=-=- TransWarp power = 22 hops -=-=-=-=-=-
	//	  ████  Planetary Defense Shielding Power Level = 0  ████
	militaryRe  = regexp.MustCompile(`^Military reaction=(\d+)%(?:, QCannon power=(\d+)%, AtmosLvl=(\d+)%, SectLvl=(\d+)%)?`)
	warpPowerRe = regexp.MustCompile(`TransWarp power = (\d+) hops`)
	shieldRe    = regexp.MustCompile(`Planetary Defense Shielding Power Level = (\d+)`)
	// The planetary TransWarp: "Sector 117 is 10 hops away from here."
	// asks to engage; "Planet is now in sector 117" once it jumped.
	warpHopsRe = regexp.MustCompile(`(?m)^Sector \d+ is (\d+) hops away from here\.`)
	warpedRe   = regexp.MustCompile(`Planet is now in sector (\d+)`)
)

// planetCitadel reads the citadel lines that follow a planet display's
// table, up to the next prompt.
func planetCitadel(p *events.PlanetInfo, ls []string) {
	for _, l := range ls {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "Planet command") || strings.HasPrefix(l, "Planet #") {
			return
		}
		if m := citadelLevelRe.FindStringSubmatch(l); m != nil {
			lv, _ := atoi(m[1])
			tr, _ := atoi(m[2])
			p.Citadel, p.Treasury = &lv, events.Ptr(int64(tr))
		} else if m := underWayRe.FindStringSubmatch(l); m != nil {
			days, _ := atoi(m[2])
			p.Building, p.BuildDays = m[1], &days
		} else if m := militaryRe.FindStringSubmatch(l); m != nil {
			p.MilitaryReaction = intp(m[1])
			if m[2] != "" {
				p.QCannonPower, p.QCannonAtmos, p.QCannonSector = intp(m[2]), intp(m[3]), intp(m[4])
			}
		} else if m := warpPowerRe.FindStringSubmatch(l); m != nil {
			p.WarpHops = intp(m[1])
		} else if m := shieldRe.FindStringSubmatch(l); m != nil {
			p.PlanetShields = intp(m[1])
		}
	}
}

func intp(s string) *int {
	n, _ := atoi(s)
	return &n
}

// citadel returns what a turn in or around a citadel showed: a build
// begun (a citadel_building notice), the treasury's balance, and
// transfers to and from it, read from the balance before and after.
func (d *Decoder) citadel(t *events.Turn, prev *events.Turn) []events.Semantic {
	var out []events.Semantic
	if m := buildBegunRe.FindStringSubmatch(t.Text); m != nil {
		n := notice("citadel_building", strings.Join(strings.Fields(m[0]), " "))
		days, _ := atoi(m[2])
		n.Count = &days
		if p := d.planet; p != nil {
			n.Planet, n.Sector = p.Name, events.Ptr(p.Sector)
		}
		out = append(out, n)
	}
	if m := warpHopsRe.FindStringSubmatch(t.Text); m != nil {
		d.hops = intp(m[1])
	}
	if m := warpedRe.FindStringSubmatch(t.Text); m != nil {
		n := notice("planet_warped", m[0])
		n.Sector, n.Count, d.hops = intp(m[1]), d.hops, nil
		if p := d.planet; p != nil {
			n.Planet, n.Number = p.Name, d.planetNumber()
			p.Sector = *n.Sector
		}
		out = append(out, n)
	}
	if prev != nil && strings.HasPrefix(strings.TrimSpace(prev.Prompt.Line), "How much to transfer?") {
		before := transferRe.FindStringSubmatch(prev.Text)
		after := transferRe.FindStringSubmatch(t.Text)
		if before != nil && after != nil {
			b0, _ := atoi(before[2])
			b1, _ := atoi(after[2])
			c1, _ := atoi(after[1])
			tr := &events.Treasury{Action: "deposit", Amount: events.Ptr(int64(b1 - b0)),
				Balance: events.Ptr(int64(b1)), Credits: events.Ptr(int64(c1))}
			if b1 < b0 {
				tr.Action, tr.Amount = "withdraw", events.Ptr(int64(b0-b1))
			}
			tr.Source = events.SourceText
			if b1 != b0 {
				out = append(out, tr)
			}
		}
	}
	if ms := treasuryRe.FindAllStringSubmatch(t.Text, -1); ms != nil {
		b, _ := atoi(ms[len(ms)-1][1])
		tr := &events.Treasury{Action: "balance", Balance: events.Ptr(int64(b))}
		tr.Source = events.SourceText
		out = append(out, tr)
	}
	return out
}
