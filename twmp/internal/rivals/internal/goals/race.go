package goals

import (
	"context"
	"slices"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// The race for planet bases: a builder whose ambition is bases plays
// for the win's planets and level as the game's page states them
// (Racing). Each planet's citadel levels are built one after another
// (13 days to level 3), so the day the last planet starts its first
// level sets the day of the win: all the planets at once, stacked in
// the first's sector, their torpedoes bought together, colonists and
// products the day each can use them (brain/builder.go), and the money
// kept for the torpedoes before gear.

// baseTarget is the planets and citadel level the planet bases win
// asks for, as the game's page shows every player; without it,
// knobs.K.BasePlanets at knobs.K.VaultLevel, or in a scored game the
// level a new planet can still finish (reachLevel: 1 in 7 days), as a
// level done after the end scores nothing.
func baseTarget(w *world.World) (planets, level int) {
	if w.Wins.Bases > 0 && w.Wins.BaseLevel > 0 {
		return w.Wins.Bases, w.Wins.BaseLevel
	}
	return knobs.K.BasePlanets, reachLevel(w, knobs.K.VaultLevel)
}

// Racing says whether a builder whose ambition is planet bases is still
// making them: fewer of its planets than the win asks for have their
// citadel at the win's level, built or under way. Until then the bases
// are its whole game (brain/builder.go): every planet is built to the
// win's level at once, colonists and products as soon as each can use
// them. Seasons before: a baron built three planets to level 2 one at
// a time before it deepened any, and left the turns to trading while
// 11M sat in a treasury; three level 3 citadels came on day 25-30, or
// never.
func Racing(w *world.World, p agent.Persona) bool {
	if !Builder(p) || w.Ambition != string(agent.PlanetBases) {
		return false
	}
	planets, level := baseTarget(w)
	if level == 0 {
		return false // too late for any level to finish
	}
	done := abandonedBases(w)
	for _, pl := range w.Estate.Planets {
		if n := w.Now(pl); n.Citadel >= level || n.Citadel == level-1 && n.BuildDays > 0 {
			done++
		}
	}
	return done < planets
}

// abandonedBases is the planets the rival abandoned (abandon.go) whose
// citadels are at the bases win's level: still its own, they count
// for the win as any other it owns.
func abandonedBases(w *world.World) int {
	_, level := baseTarget(w)
	n := 0
	for _, pl := range w.Estate.Abandoned {
		if w.Now(pl).Citadel >= level {
			n++
		}
	}
	return n
}

// torpedoes is the Genesis torpedoes to buy on a trip to the StarDock:
// one, or for a builder racing for bases one for each planet still to
// make, as far as the ship carries them and the wealth covers them at
// knobs.K.BaseTorpedoAt each, so the next planets cost no trip there.
// Seasons that asked 100,000 of wealth for each bought one a trip with
// the baron's 100,000 of days 2-7, and the third planet, which sets the
// day of the win, came on day 5 alone, on day 9 beside two merchants.
func torpedoes(w *world.World, p agent.Persona) int {
	if !Racing(w, p) {
		return 1
	}
	planets, _ := baseTarget(w)
	n := planets - len(w.Estate.Planets)
	if lim := w.Status.ShipLimits; lim != nil && lim.GenesisTorpedoes > 0 {
		n = min(n, lim.GenesisTorpedoes)
	}
	n = min(n, int((w.Wealth()+w.Treasuries())/int64(max(1, knobs.K.BaseTorpedoAt))))
	return max(1, n)
}

// torpedoesLeft is the Genesis torpedoes a builder racing for bases
// has still to buy: its planets still to make, less those aboard.
func torpedoesLeft(w *world.World, p agent.Persona) int {
	if !Racing(w, p) {
		return 0
	}
	planets, _ := baseTarget(w)
	n := planets - len(w.Estate.Planets)
	if g := w.Status.Gear; g != nil {
		n -= g.GenesisTorpedoes
	}
	return max(0, n)
}

// stackSite is the sector of its own planets where a builder racing
// for bases makes the next one, or 0: its first planet's, while it
// holds fewer than maxStack and no other trader is in reach (claimed).
// A veteran stacks its planets: the colonist trips are as short as the
// first planet's (the nearest site to Terra it found), one sector's
// approach is guarded for all, and no day goes on finding a site (in
// seasons a racing baron waited one to four days for its next site, and
// its third planet came 7-16 hops from Sol). The game allows five
// planets in a sector unless its sysop says otherwise.
func stackSite(w *world.World, p agent.Persona) int {
	if planets, _ := baseTarget(w); !Racing(w, p) || len(w.Estate.Planets) == 0 || len(w.Estate.Planets) >= planets {
		return 0
	}
	s := w.Estate.Planets[0].Sector
	n := 0
	for _, pl := range w.Estate.Planets {
		if pl.Sector == s {
			n++
		}
	}
	// Its first planet's site was confirmed when it was chosen; what
	// was learned since may make it no spot at all (a lane, once the
	// lanes are charted), which changes nothing for a planet there. A
	// back door found since does.
	if k, _ := w.SpotKey(s); n >= maxStack || claimed(w, s) || k != 0 && w.Backdoor[k] {
		return 0
	}
	return s
}

// maxStack is the most planets a builder stacks in one sector: the
// game's default limit of five (a sysop's lower limit refuses the
// torpedo, and Genesis chooses apart). At three, a baron racing for
// four bases spent days 5-9 looking for a fourth site 5-7 hops from
// Sol, and that planet's citadel set the day of the win.
const maxStack = 5

// raceReserve is the credits a builder racing for planet bases keeps
// for the torpedoes it has still to buy, knobs.K.BaseTorpedoAt each
// (part of raceNeed): the last planet's torpedo sets the day the bases
// are done. Seasons spent 52,000 on shields on day 6 while the third
// torpedo waited for the money.
func raceReserve(w *world.World, p agent.Persona) int64 {
	return int64(torpedoesLeft(w, p)) * int64(knobs.K.BaseTorpedoAt)
}

// HaulFirst says whether a racing builder hauls before it takes
// colonists to planet to: the planet short of products comes first in
// buildOrder (a planet with no level under way before one building, and
// in the order made), so each planet's next level starts as soon as it
// can, one after another. Seasons took colonists to the second planet
// for two days while the first, its colonists aboard, waited on its
// products.
func HaulFirst(w *world.World, p agent.Persona, to *world.Planet) bool {
	if !Racing(w, p) || to == nil || !WantHaul(w, p) {
		return false
	}
	pl, _, _ := Shortage(w, p)
	if pl == nil {
		return false
	}
	order := buildOrder(w)
	return slices.Index(order, pl) < slices.Index(order, to)
}

// raceFloat is the credits a builder racing for planet bases keeps,
// once every planet's first level is under way, against the loss of
// its ship: about a Taurean Mule's price, knobs.K.BaseShipFloat. Holds,
// gear and hauls leave it, and the treasury restores it (keepAboard),
// so a ship destroyed is bought back the same day. A season's baron
// spent all it made on holds, lost its Mule on day 11 with 12,000 to
// its name, flew a 10-hold GunStar after, and its last two planets
// never reached level 4. Kept sooner, the float starved the first
// levels' products: the third began on day 7.
func raceFloat(w *world.World, p agent.Persona) int64 {
	if planets, _ := baseTarget(w); !Racing(w, p) || len(w.Estate.Planets) < planets {
		return 0
	}
	for _, pl := range w.Estate.Planets {
		if n := w.Now(pl); n.Citadel == 0 && n.BuildDays == 0 {
			return 0 // a first level still to start: it sets the day of the win
		}
	}
	return int64(knobs.K.BaseShipFloat)
}

// raceNeed is the money a builder racing for planet bases still needs
// before it can start each planet's next level: the torpedoes still to
// buy (raceReserve), the products each planet made lacks for its next
// level (at an empty port's price, after what the planet makes in a
// day), and a first level's products for each planet still to make.
// Holds past knobs.K.BaseHolds and gear wait for it (Shopping), and
// short of it the builder trades part of the day (RaceShort). Seasons
// bought 100,000 of holds on days 3-6, at up to 2,500 a hold, while the
// planets waited days on 20,000 of equipment.
func raceNeed(w *world.World, p agent.Persona) int64 {
	if !Racing(w, p) {
		return 0
	}
	planets, top := baseTarget(w)
	need := raceReserve(w, p)
	cost := func(lv int, have, daily [3]int) int64 {
		want, ok := citadelNeed[lv]
		if !ok || lv > top {
			return 0
		}
		n := int64(0)
		for g, prod := range world.Products {
			n += int64(max(0, want[g+1]-have[g]-daily[g])) * int64(world.UnitCost(prod, 0))
		}
		return n
	}
	for _, pl := range w.Estate.Planets {
		n := w.Now(pl)
		need += cost(nextLevel(n), n.Amount, n.Daily)
	}
	if left := planets - len(w.Estate.Planets); left > 0 {
		need += int64(left) * cost(1, [3]int{}, [3]int{})
	}
	return need
}

// RaceShort says whether a racing builder's wealth (treasuries counted)
// is short of raceNeed: it must trade as well as build
// (brain/builder.go gives its planets knobs.K.BaseShare of the day).
// Before, it traded half of every day its wealth was under 100,000,
// with the money for its products in hand.
func RaceShort(w *world.World, p agent.Persona) bool {
	return w.Wealth()+w.Treasuries() < raceNeed(w, p)
}

// WantRaceDraw is what a racing builder draws from the bank or its
// treasury to haul products with, 0 for none: a planet waits on
// products the credits aboard can't buy (hauls spend only those), and
// the money is banked. Seasons went to the port 21 times in a day for
// equipment with 100,000 in the bank and nothing aboard.
func WantRaceDraw(w *world.World, p agent.Persona) int64 {
	if !Racing(w, p) || w.InPod() {
		return 0
	}
	pl, prod, short := Shortage(w, p)
	if pl == nil || haulable(w, p, prod) >= min(short, haulMin*3) {
		return 0
	}
	return max(0, min(raceNeed(w, p)-raceReserve(w, p)+floatAboard(w, p), w.Bank+w.Treasuries()))
}

// floatAboard is what of raceFloat the bank doesn't hold: the float
// may be banked (untaxed, and the StarDock sells the ship), but what
// the bank lacks stays aboard.
func floatAboard(w *world.World, p agent.Persona) int64 {
	return max(0, raceFloat(w, p)-w.Bank)
}

// RaceDraw draws WantRaceDraw from the bank at the StarDock (a
// treasury is drawn on with Stash).
type RaceDraw struct {
	Need int64
	done bool
}

func (*RaceDraw) Name() string { return "draw" }

func (d *RaceDraw) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if d.done || w.Bank == 0 {
		return agent.Done, nil
	}
	if here, st, err := goShop(ctx, r, "draw", w.StarDock()); !here {
		return st, err
	}
	d.done = true
	return agent.Done, withdraw(ctx, r, d.Need)
}
