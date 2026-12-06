package twtext

import (
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// confirmRules match prompts that ask before an action against someone
// else, or one that cannot be undone. Prompt lines are from captured
// 1.03d sessions (testdata). Groups: who, ship, max.
var confirmRules = []struct {
	action, answer string
	re             *regexp.Regexp
}{
	{"attack_ship", events.PromptYesNo, regexp.MustCompile(`^Attack (?P<who>.+?)'s (?P<ship>.+?) \([\d,]+-[\d,]+\) \(Y/N\)`)},
	{"attack_ship", events.PromptNumber, regexp.MustCompile(`^How many fighters do you wish to use \(0 to (?P<max>[\d,]+)\)`)},
	{"deploy_fighters", events.PromptNumber, regexp.MustCompile(`^How many fighters do you want defending this sector\?`)},
	{"deploy_mines", events.PromptNumber, regexp.MustCompile(`^How many mines do you want defending this sector\?`)},
	{"genesis", events.PromptYesNo, regexp.MustCompile(`^Do you wish to launch one \(Y/N\)`)},
	{"kill_colonists", events.PromptYesNo, regexp.MustCompile(`^Do you wish to kill off some Colonists\?`)},
	{"detonate_planet", events.PromptYesNo, regexp.MustCompile(`^<DANGER> Are you sure you want to do this\?`)},
	{"attack_port", events.PromptYesNo, regexp.MustCompile(`^Are you sure you want to really destroy this port\?`)},
	// Asked each round of the battle, after "You have 2000 fighters and
	// 0 shields left."
	{"attack_port", events.PromptNumber, regexp.MustCompile(`^How many fighters do you wish to use\?$`)},
}

// "You have 2,000 fighters available." before a deploy prompt.
// "You have 2000 fighters and 0 shields left." in a port battle.
var availableRe = regexp.MustCompile(`^You have ([\d,]+) (?:fighters|mines) (?:available|and [\d,]+ shields left)`)

// confirm returns the confirm event for t's prompt, if it asks one.
func (d *Decoder) confirm(t *events.Turn, prev *events.Turn) *events.Confirm {
	line := strings.TrimSpace(t.Prompt.Line)
	for _, r := range confirmRules {
		m := r.re.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		c := &events.Confirm{Action: r.action, Answer: r.answer, Cancel: "n",
			Sector: sectorOf(d.sector), Text: line}
		c.Source = events.SourceText
		if r.answer == events.PromptNumber {
			c.Cancel = "0\r"
		}
		for i, name := range r.re.SubexpNames() {
			switch name {
			case "who":
				c.Who = m[i]
			case "ship":
				c.Ship = m[i]
			case "max":
				if n, ok := atoi(m[i]); ok {
					c.Max = &n
				}
			}
		}
		if _, a := findLine(t.Text, availableRe); a != nil && c.Max == nil {
			if n, ok := atoi(a[1]); ok {
				c.Max = &n
			}
		}
		switch r.action {
		case "attack_ship":
			// The fighters question goes on with the ship asked about.
			// Without one, it is the fighters guarding the sector the
			// player chose to attack ("Option? (A,D,I,R,?)").
			if c.Who == "" && d.attack != nil {
				c.Who, c.Ship = d.attack.Who, d.attack.Ship
			} else if h := d.hail; c.Who == "" && h != nil && promptMatch(prev, hailRe) != nil {
				// A at a ship's hail: the fighters go against that ship.
				c.Who, c.Ship = h.Who, h.Ship
			} else if c.Who == "" {
				c.Action = "attack_fighters"
				if s := d.sector; s != nil && s.Fighters != nil && s.Fighters.Owner != "yours" {
					c.Who = s.Fighters.Owner
				}
			}
			d.attack = c
		case "attack_port":
			// The same question at a planet's fighters, which stopped
			// the landing.
			if g := d.guarded(); g != nil {
				c.Action, c.Planet = "attack_planet", g.Planet
				d.attack = c
				break
			}
			if s := d.sector; s != nil && s.Port != nil {
				c.Who = s.Port.Name
			}
			d.attack = c
		case "kill_colonists", "detonate_planet":
			if p := d.planet; p != nil {
				c.Planet, c.Who = p.Name, p.Owner
			}
		}
		return c
	}
	return nil
}

var (
	// "You lost 200 fighter(s), 1406 remain.", or against deployed
	// fighters "You lost 199 fighter(s)".
	lostRe = regexp.MustCompile(`^You lost ([\d,]+) fighter\(s\)(?:, ([\d,]+) remain\.)?$`)
	// "You destroyed 117 enemy fighters, 1583 remain.", or "You
	// destroyed 200 enemy fighters." (all of them: "You destroyed all
	// the fighters." follows).
	killedRe = regexp.MustCompile(`^You destroyed ([\d,]+) enemy fighters(?:, ([\d,]+) remain)?\.`)
	// "You destroyed all the fighters, the planet is cleared to
	// invade!" against a planet's.
	allRe = regexp.MustCompile(`^You destroyed all the fighters(?:\.|, the planet is cleared)`)
	useRe = regexp.MustCompile(`^How many fighters do you wish to use`)
)

// combat returns the report of the player's attack in t, if any.
func (d *Decoder) combat(t *events.Turn, prev *events.Turn) *events.Combat {
	l, m := findLine(t.Text, lostRe)
	if m == nil {
		return nil
	}
	c := &events.Combat{Text: l, Sector: sectorOf(d.sector)}
	c.Source = events.SourceText
	c.Lost, _ = atoi(m[1])
	if n, ok := atoi(m[2]); ok {
		c.Left = &n
	}
	if l, k := findLine(t.Text, killedRe); k != nil {
		c.Text += "\n" + l
		n, _ := atoi(k[1])
		c.Killed = &n
		if e, ok := atoi(k[2]); ok {
			c.EnemyLeft = &e
		}
	}
	if l, _ := findLine(t.Text, allRe); l != "" {
		c.Text += "\n" + l
		c.EnemyLeft = events.Ptr(0)
	}
	if promptMatch(prev, useRe) != nil {
		if n, ok := answer(prev, t.Keys); ok {
			c.Sent = &n
		}
	}
	if a := d.attack; a != nil && a.Action == "attack_port" {
		c.Port = a.Who
	} else if a != nil && a.Action == "attack_planet" {
		c.Planet = a.Planet
		if c.EnemyLeft == nil || *c.EnemyLeft > 0 {
			planetRound(c, t.Text)
		}
	} else if a != nil {
		c.Who = a.Who
	}
	return c
}
