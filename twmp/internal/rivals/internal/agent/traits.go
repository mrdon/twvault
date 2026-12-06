package agent

import (
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// Trait is a rival's hidden trait: how it reacts to a leader and to
// its own plans (victories.md, "Variety"). Players learn it only by
// watching.
type Trait string

const (
	// Opportunist turns to stopping whoever is close to winning.
	Opportunist Trait = "opportunist"
	// Stubborn never changes its ambition.
	Stubborn Trait = "stubborn"
	// Spoiler goes after the leader whatever its own ambition.
	Spoiler Trait = "spoiler"
	// Turtle fortifies what it has first: defending scores higher.
	Turtle Trait = "turtle"
)

// Traits is every trait, in a fixed order for seeded draws.
var Traits = []Trait{Opportunist, Stubborn, Spoiler, Turtle}

// drawTrait draws a trait weighted by the persona, so a race's numbers
// decide its traits' odds: pirates are mostly opportunists and
// spoilers, barons turtles. Each has some chance, so a race is never
// all one trait.
func (p Persona) drawTrait(r *rand.Rand) Trait {
	w := []int{
		1 + p.Boldness + 10 - p.Loyalty, // opportunist: bold and loosely held
		1 + 10 - p.Forgiveness + 2,      // stubborn: slow to let go
		1 + p.Raid + p.Boldness/2,       // spoiler: a raider's taste for the top
		1 + p.Defend + p.Build,          // turtle: has something to guard
	}
	total := 0
	for _, x := range w {
		total += x
	}
	n := r.IntN(total)
	for i, x := range w {
		if n < x {
			return Traits[i]
		}
		n -= x
	}
	return Turtle
}

// Ambition is the win a rival reaches for over many days
// (victories.md, "The ambition layer"), or none: some rivals are the
// cast, not contenders. Until the goals each needs exist it only tilts
// the daily focus and shows in the log.
type Ambition string

const (
	AreaOfControl  Ambition = "area"
	PlanetBases    Ambition = "bases"
	Capitals       Ambition = "capitals"
	MostMoney      Ambition = "money"
	MostExperience Ambition = "experience"
	NoAmbition     Ambition = "none"
)

// Ambitions is every ambition, in a fixed order for seeded picks.
var Ambitions = []Ambition{AreaOfControl, PlanetBases, Capitals, MostMoney, MostExperience, NoAmbition}

// Focus is what a rival's day is about, chosen at login by the
// Strategist (brain/strategist.go).
type Focus string

const (
	Trade   Focus = "trade"
	Explore Focus = "explore"
	Raid    Focus = "raid"
	Revenge Focus = "revenge"
	Defend  Focus = "defend"
	Build   Focus = "build"
	// Steal is a day on the evil path: busting planets, killing
	// colonists, sell-steal (brain/thief.go). Only an Evil persona.
	Steal Focus = "steal"
)

// Foci is every focus, in a fixed order for scoring and seeded picks.
// Steal comes last so the others keep their order.
var Foci = []Focus{Trade, Explore, Raid, Revenge, Defend, Build, Steal}

// leans is victories.md's table: the foci each ambition tilts toward.
var leans = map[Ambition][]Focus{
	AreaOfControl:  {Defend, Raid, Revenge},
	PlanetBases:    {Build, Defend},
	Capitals:       {Explore, Raid, Revenge, Defend, Build}, // the capital is the first planet
	MostMoney:      {Trade, Steal},
	MostExperience: {Trade, Raid, Revenge},
}

// Leans says whether an ambition tilts the day toward a focus.
func (a Ambition) Leans(f Focus) bool { return slices.Contains(leans[a], f) }

// noneScore is what "just a trader" scores as an ambition: about a
// merchant's second choice, so some rivals settle for it.
const noneScore = 9

// AmbitionScores scores each ambition from the flavors it needs
// (victories.md's "High flavors" column), plus, once the rival has
// played (w not nil), a little for being well on the way by its own
// state: credits, experience, fighters. Only its own state counts: it
// knows nothing of the others' (fog of war).
func (p Persona) AmbitionScores(w *world.World) []Option {
	type term struct {
		name string
		v    int
	}
	var exp, wealth, fighters int64
	if w != nil {
		// Fighters left in its realm count as much as those aboard.
		wealth, fighters = w.Wealth(), int64(w.Fighters()+w.RealmFighters())
		if w.Status.Experience != nil {
			exp = int64(*w.Status.Experience)
		}
	}
	on := func(ok bool) int {
		if ok {
			return 3
		}
		return 0
	}
	table := map[Ambition][]term{
		AreaOfControl:  {{"Defend", p.Defend}, {"Raid", p.Raid}, {"fighters", on(fighters >= 2000)}},
		PlanetBases:    {{"Build", p.Build}, {"Defend", p.Defend}},
		Capitals:       {{"Raid", p.Raid}, {"Explore", p.Explore}},
		MostMoney:      {{"Trade", p.Trade}, {"Hoard", p.Hoard}, {"wealth", on(wealth >= 500000)}},
		MostExperience: {{"Trade", p.Trade}, {"Raid", p.Raid}, {"experience", on(exp >= 1000)}},
		NoAmbition:     {{"base", noneScore}},
	}
	var out []Option
	for _, a := range Ambitions {
		o := Option{Name: string(a)}
		for _, t := range table[a] {
			if t.v == 0 && t.name != "base" {
				continue
			}
			if o.Why != "" {
				o.Why += " + "
			}
			o.Why += fmt.Sprintf("%s %d", t.name, t.v)
			o.Score += t.v
		}
		out = append(out, o)
	}
	return out
}
