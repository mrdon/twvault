package twtext

import (
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// Landing on a planet whose fighters stop it (1.03d, from level 2 up: the
// Combat Control Computer): "You have to destroy the fighters defending
// the planet to land.", "Fighters: 30000 / 1000" (the player's, then the
// planet's), then "Option? (A,I,R,?):?". A attacks them ("How many
// fighters do you wish to use?"), each round reported as "You lost 300
// fighter(s)", "You destroyed 109 enemy fighters." and the fighters line
// again; the last one ends "You destroyed all the fighters, the planet
// is cleared to invade!", the planet's display and the planet prompt.
// Captured December 2026 (testdata/103d_invade*.jsonl).
var (
	planetOptionRe   = regexp.MustCompile(`^Option\? \(A,I,R,\?\)`)
	planetFightersRe = regexp.MustCompile(`^Fighters: ([\d,]+) / ([\d,]+)$`)
	// A level 5 citadel's shields come first: "██ This is a SHIELDED
	// planet, you must destroy the shields to land! ██", "Fighters: 17508
	// / Shields 200"; a round "You destroyed 25 Planetary Shields", the
	// last "You destroyed all the Shields, now wipe out the fighters!".
	planetShieldsRe = regexp.MustCompile(`^Fighters: ([\d,]+) / Shields ([\d,]+)$`)
	shieldsHitRe    = regexp.MustCompile(`^You destroyed ([\d,]+) Planetary Shields`)
	shieldsGoneRe   = regexp.MustCompile(`^You destroyed all the Shields`)
	landOnRe        = regexp.MustCompile(`^Land on which planet`)
)

// planetGuard returns the encounter when t's prompt is a planet's
// fighters stopping the landing.
func (d *Decoder) planetGuard(t *events.Turn, prev *events.Turn) *events.Encounter {
	if !planetOptionRe.MatchString(strings.TrimSpace(t.Prompt.Line)) {
		return nil
	}
	e := &events.Encounter{Sector: sectorOf(d.sector), Kind: "planet", Planet: d.landing}
	e.Source = events.SourceText
	if _, m := lastLine(t.Text, planetFightersRe); m != nil {
		own, _ := atoi(m[1])
		theirs, _ := atoi(m[2])
		e.Own, e.Fighters = &own, &theirs
	}
	if _, m := lastLine(t.Text, planetShieldsRe); m != nil {
		own, _ := atoi(m[1])
		sh, _ := atoi(m[2])
		e.Own, e.Shields = &own, &sh
	}
	d.standoff = e
	return e
}

// noteLanding remembers the planet a landing chose: the one picked
// from the game's list of the sector's planets, or the sector's only
// one. Pauses (a quasar cannon's blast) may come before the fighters.
func (d *Decoder) noteLanding(t *events.Turn, prev *events.Turn) {
	if promptMatch(prev, landOnRe) != nil {
		d.landing = ""
		if n, ok := answer(prev, t.Keys); ok {
			for _, m := range registryRe.FindAllStringSubmatch(prev.Text, -1) {
				if k, _ := atoi(m[1]); k == n {
					d.landing = strings.TrimSpace(m[2])
				}
			}
		}
		return
	}
	if prev != nil && prev.Prompt.Kind == events.PromptCommand && strings.EqualFold(strings.TrimSpace(t.Keys), "l") {
		d.landing = ""
		if d.sector != nil && len(d.sector.Planets) == 1 {
			d.landing = d.sector.Planets[0].Name
		}
	}
}

// registryRe finds the planets the game lists to land on: "    <  1>
// Terra" (as the land action reads them).
var registryRe = regexp.MustCompile(`(?m)^[ \t]*<[ \t]*(\d+)>[ \t](.*?)(?:[ \t]{2,}|[ \t]*$)`)

// guarded reports whether the player is fighting a planet's fighters.
func (d *Decoder) guarded() *events.Encounter {
	if s := d.standoff; s != nil && s.Kind == "planet" {
		return s
	}
	return nil
}

// planetRound fills in a round against a planet's fighters: the
// fighters line after it gives what is left on both sides.
func planetRound(c *events.Combat, text string) {
	if l, m := findLine(text, shieldsHitRe); m != nil {
		n, _ := atoi(m[1])
		c.ShieldsKilled = &n
		c.Text += "\n" + l
		if l, _ := findLine(text, shieldsGoneRe); l != "" {
			c.Text += "\n" + l
			c.EnemyShields = events.Ptr(0)
		}
	}
	if _, m := lastLine(text, planetFightersRe); m != nil {
		own, _ := atoi(m[1])
		theirs, _ := atoi(m[2])
		c.Left, c.EnemyLeft = &own, &theirs
	}
	if _, m := lastLine(text, planetShieldsRe); m != nil {
		own, _ := atoi(m[1])
		sh, _ := atoi(m[2])
		c.Left, c.EnemyShields = &own, &sh
	}
}
