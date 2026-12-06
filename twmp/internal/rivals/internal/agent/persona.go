package agent

import "math/rand/v2"

// Persona is who a rival is (bot-architecture.md, "Races and
// persona"): flavors say what it likes doing, dials how it behaves,
// and a hidden trait and an ambition what it reaches for. Each number
// is 0-10. Knobs are how every rival plays; a persona is how this one
// differs, so two rivals in the same spot can choose differently, each
// in character. Values here are a rival's own, after its jitter.
type Persona struct {
	// Flavors.

	// Trade is how much it lives by trading.
	Trade int `json:"trade"`
	// Raid is how much it hunts other traders' ships for the credits
	// aboard: past RaidFrom it arms up and spends part of each day
	// hunting, the more the higher.
	Raid int `json:"raid"`
	// Build is how much it wants planets of its own.
	Build int `json:"build"`
	// Defend is how much it guards what it has: shields, guard
	// fighters, a safe place to park.
	Defend int `json:"defend"`
	// Explore is how far it looks before it settles, and how much of a
	// day it will spend on the map.
	Explore int `json:"explore"`
	// Hoard is how much it saves rather than spends on gear.
	Hoard int `json:"hoard"`
	// Villainy is how ready it is to turn evil: from EvilFrom it
	// kills colonists and busts planets to get below the alignment
	// ports' thieves need, then steals for a living (brain/thief.go).
	Villainy int `json:"villainy,omitempty"`

	// Dials.

	// Boldness is how much risk it takes: answering threats with
	// force rather than distance.
	Boldness int `json:"boldness"`
	// Forgiveness is how soon it lets a grudge go.
	Forgiveness int `json:"forgiveness"`
	// Loyalty is how well it keeps to allies (no corps yet).
	Loyalty int `json:"loyalty"`
	// Chattiness is how often it writes (no mail yet).
	Chattiness int `json:"chattiness"`

	// Trait is its hidden trait; drawn by Jitter when a preset leaves
	// it empty.
	Trait Trait `json:"trait,omitempty"`
	// Ambition is the win it reaches for on day one; drawn by Jitter
	// when a preset leaves it empty. It may change later: the rival's
	// memory keeps the current one (brain/ambition.go).
	Ambition Ambition `json:"ambition,omitempty"`
}

// RaidFrom is the Raid from which a rival hunts at all; below it, Raid
// only colours how it answers an attack.
const RaidFrom = 5

// Presets are personas by name, for seasons and for races to start
// from. Merchant, Pirate and Planet Baron ("baron") are bots.md's
// archetypes; careful, reckless and raider are a merchant at either end
// of Caution and a half-pirate, kept for seasons that name them. Defend
// and Boldness are set so Caution() gives each its old Caution value
// (merchant 4, careful 9, reckless 0, raider 3, pirate 2). A merchant's
// other numbers are the neutral 5 where a persona scales a knob, or
// set so the scaled knob equals the default (Hoard 7, Defend 3; see
// goals/persona.go), so merchants play as they did before personas.
var Presets = map[string]Persona{
	"merchant": {Trade: 10, Raid: 0, Build: 2, Defend: 3, Explore: 5, Hoard: 7,
		Boldness: 5, Forgiveness: 5, Loyalty: 6, Chattiness: 5},
	"careful": {Trade: 10, Raid: 0, Build: 3, Defend: 9, Explore: 4, Hoard: 7,
		Boldness: 2, Forgiveness: 5, Loyalty: 7, Chattiness: 4},
	"reckless": {Trade: 10, Raid: 0, Build: 1, Defend: 0, Explore: 7, Hoard: 3,
		Boldness: 10, Forgiveness: 7, Loyalty: 4, Chattiness: 6},
	"raider": {Trade: 5, Raid: 8, Build: 1, Defend: 2, Explore: 6, Hoard: 4,
		Boldness: 7, Forgiveness: 3, Loyalty: 4, Chattiness: 6},
	"pirate": {Trade: 3, Raid: 10, Build: 1, Defend: 2, Explore: 7, Hoard: 2,
		Boldness: 9, Forgiveness: 2, Loyalty: 3, Chattiness: 7},
	"baron": {Trade: 5, Raid: 1, Build: 10, Defend: 9, Explore: 4, Hoard: 6,
		Boldness: 4, Forgiveness: 4, Loyalty: 8, Chattiness: 3},
	// A warlord trades to pay for fighters and leaves them in sector
	// after sector, for area of control (goals/realm.go). Boldness 5 (at
	// most 6 with jitter) keeps its fighters in toll mode, Raid 3 (at
	// most 4) keeps it from hunting, and its Defend + Raid make area its
	// ambition and keep it there when reconsidered.
	"warlord": {Trade: 6, Raid: 3, Build: 1, Defend: 7, Explore: 6, Hoard: 4,
		Boldness: 5, Forgiveness: 4, Loyalty: 6, Chattiness: 4, Ambition: AreaOfControl},
	// A thief trades its way to a ship and experience, then goes evil
	// and lives by sell-steal (brain/thief.go). Pirates stay good: their
	// trade is other ships, not ports.
	"thief": {Trade: 7, Raid: 2, Build: 1, Defend: 4, Explore: 5, Hoard: 4,
		Boldness: 6, Forgiveness: 4, Loyalty: 3, Chattiness: 5, Villainy: 9},
}

// EvilFrom is the Villainy from which a rival takes the evil path.
// Presets are at most 4 below it or at 9, so jitter never turns a
// merchant evil or a thief good.
const EvilFrom = 6

// Evil says whether the rival takes the evil path.
func (p Persona) Evil() bool { return p.Villainy >= EvilFrom }

// Caution is how strongly the rival answers threats: armed traders
// seen, its fighters or ship destroyed. A cautious trader carries more
// fighters, prefers a ship that can carry them, and parks overnight
// out of the way with fighters guarding it. It is the mean of Defend
// and timidity (10 - Boldness), rounded up: it replaced a Caution
// field when Defend and Boldness came, and gives the presets the same
// values.
func (p Persona) Caution() int { return (p.Defend + 10 - p.Boldness + 1) / 2 }

// Hunts says whether the rival hunts other traders.
func (p Persona) Hunts() bool { return p.Raid >= RaidFrom }

// IsZero says whether no persona was given.
func (p Persona) IsZero() bool { return p == Persona{} }

// Jitter returns p with each flavor and dial moved by up to one either
// way, from the rival's own random source: two rivals of one preset
// differ a little, as Civ V's leaders did. It then draws the hidden
// trait and the day-one ambition, if p has none, from the jittered
// numbers. Trade and Raid are drawn first, as before the other flavors
// came, so a rival keeps the Trade and Raid it had then.
func (p Persona) Jitter(r *rand.Rand) Persona {
	for _, v := range []*int{&p.Trade, &p.Raid, &p.Defend, &p.Build, &p.Explore, &p.Hoard,
		&p.Boldness, &p.Forgiveness, &p.Loyalty, &p.Chattiness} {
		*v = min(10, max(0, *v+r.IntN(3)-1))
	}
	if p.Trait == "" {
		p.Trait = p.drawTrait(r)
	}
	if p.Ambition == "" {
		p.Ambition = Ambition(Pick(p.AmbitionScores(nil), r).Name)
	}
	// Last, so the draws above are the ones every rival had before
	// Villainy came. A preset without any keeps none.
	if p.Villainy > 0 {
		p.Villainy = min(10, max(0, p.Villainy+r.IntN(3)-1))
	}
	return p
}

// Scale is a knob's value leaned by a persona number v: the knob itself
// at 5, half of it at 0 and one and a half times it at 10. Knobs stay
// the defaults every rival shares; a persona leans them.
func Scale(knob, v int) int { return knob * (5 + v) / 10 }
