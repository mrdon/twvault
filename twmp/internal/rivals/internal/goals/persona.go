package goals

import (
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
)

// The numbers goals take from the persona and the day's focus. Each
// leans a knob (knobs.K stays the default every rival shares), and the
// merchant preset's numbers are chosen so a merchant gets the knob
// itself: personas add variety around the tuned play, they don't
// replace it.

// pairsWanted is the pairs a rival knows before choosing one: an
// explorer looks for more, and an explore-focus day for one more still.
func pairsWanted(r *agent.Rival) int {
	n := knobs.K.PairsWanted + (r.P.Explore-5)/2
	if r.Focus == agent.Explore {
		n++
	}
	return max(1, n)
}

// exploreMoves is how far a rival will look for pairs before choosing
// anyway: by its Explore, and more on an explore-focus day.
func exploreMoves(r *agent.Rival) int {
	n := agent.Scale(knobs.K.ExploreMoves, r.P.Explore)
	if r.Focus == agent.Explore {
		n = n * knobs.K.ExploreFocus / 100
	}
	return n
}

// exploreFirst is the moves an explore-focus day spends exploring
// before it chooses a pair at all, even yesterday's: the day is for the
// map, so the rival walks away from the pairs it and everyone near it
// already know, which spreads rivals over more pairs. Other days: none.
func exploreFirst(r *agent.Rival) int {
	if r.Focus != agent.Explore {
		return 0
	}
	return agent.Scale(knobs.K.ExploreMoves, r.P.Explore)
}

// exploreBelow is the pay (credits a hold a turn) under which a rival
// would rather explore than trade the best pair it knows: an
// explore-focus day settles for less looking.
func exploreBelow(r *agent.Rival) int {
	if r.Focus == agent.Explore {
		return knobs.K.ExploreBelow * knobs.K.ExploreFocus / 100
	}
	return knobs.K.ExploreBelow
}

// pickWithin is how picky a rival is about pairs: it chooses by seed
// among pairs paying within this percent of the best. A born trader
// (Trade 10) keeps to the knob; one that trades only to fund other
// things takes any decent pair, which also spreads rivals over the map.
func pickWithin(r *agent.Rival) int {
	return knobs.K.PickWithin * (20 - r.P.Trade) / 10
}

// gearSpend is the share (percent) of spare credits spent on fighters
// and shields: a hoarder saves, a spender arms. Hoard 7 (a merchant)
// gives 1/GearShare.
func gearSpend(p agent.Persona) int {
	return 100 * (15 - p.Hoard) / 8 / max(1, knobs.K.GearShare)
}

// gearSplit is the fighters' and shields' shares of the gear budget: a
// raider wants fighters to attack with, a defender shields. A merchant
// (Raid 0, Defend 3) splits evenly, as before personas.
func gearSplit(p agent.Persona) (fighters, shields int) {
	return 3 + p.Raid, max(1, p.Defend)
}

// shieldFloor is the shields carried even while saving: more for a
// defender, most for a turtle.
func shieldFloor(p agent.Persona) int {
	n := knobs.K.ShieldFloor * (2 + p.Defend) / 5
	if p.Trait == agent.Turtle {
		n = n * 3 / 2
	}
	return n
}

// ScoutTurns is the turns a day spent looking for the StarDock.
func ScoutTurns(r *agent.Rival) int {
	return agent.Scale(knobs.K.ScoutTurns, r.P.Explore)
}
