package goals

import (
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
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
// knobs.K.BasePlanets at knobs.K.VaultLevel.
func baseTarget(w *world.World) (planets, level int) {
	if w.Wins.Bases > 0 && w.Wins.BaseLevel > 0 {
		return w.Wins.Bases, w.Wins.BaseLevel
	}
	return knobs.K.BasePlanets, knobs.K.VaultLevel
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
	done := 0
	for _, pl := range w.Estate.Planets {
		if n := w.Now(pl); n.Citadel >= level || n.Citadel == level-1 && n.BuildDays > 0 {
			done++
		}
	}
	return done < planets
}

// torpedoes is the Genesis torpedoes to buy on a trip to the StarDock:
// one, or for a builder racing for bases one for each planet still to
// make, as far as the ship carries them and the wealth covers them at
// knobs.K.BaseGenesisAt each, so the next planets cost no trip there.
func torpedoes(w *world.World, p agent.Persona) int {
	if !Racing(w, p) {
		return 1
	}
	planets, _ := baseTarget(w)
	n := planets - len(w.Estate.Planets)
	if lim := w.Status.ShipLimits; lim != nil && lim.GenesisTorpedoes > 0 {
		n = min(n, lim.GenesisTorpedoes)
	}
	n = min(n, int((w.Wealth()+w.Treasuries())/int64(max(1, knobs.K.BaseGenesisAt))))
	return max(1, n)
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
// from gear (holds still come first: they are its colonist trips and
// its income) while it has planets still to make: the next Genesis
// (knobs.K.BaseGenesisAt) comes first, as the last planet's torpedo
// sets the day the bases are done. A season spent 52,000 on shields on
// day 6 while the third torpedo waited for the money.
func raceReserve(w *world.World, p agent.Persona) int64 {
	if !Racing(w, p) || w.Status.Gear != nil && w.Status.Gear.GenesisTorpedoes > 0 {
		return 0
	}
	if planets, _ := baseTarget(w); len(w.Estate.Planets) >= planets {
		return 0
	}
	return int64(knobs.K.BaseGenesisAt)
}

// RaceShort says whether a racing builder's wealth (treasuries counted)
// is under knobs.K.BaseGenesisAt: short of the next torpedo and a
// level's products, it must trade as well as build.
func RaceShort(w *world.World) bool {
	return w.Wealth()+w.Treasuries() < int64(knobs.K.BaseGenesisAt)
}
