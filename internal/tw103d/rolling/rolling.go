// Package rolling is the game side of rolling turns: a host that grants
// turns itself, with 1.03d's daily refill patched out
// (fixes.RollingTurns), reads and sets one trader's turns between calls
// through it. It touches only the caller's own records, so a host can
// use it without seeing anyone else's (docs/events.md, fog of war).
package rolling

import (
	"strings"

	"github.com/mrdon/twvault/internal/tw103d/twdata"
)

// Trader is what a grant needs to know of the caller's trader.
type Trader struct {
	Turns int
	// DayShare is their ship's share of the game's turns a day
	// (twdata.ShipClass.DayShare); PerDay is the game's turns a day.
	DayShare float64
	PerDay   int
	// Destroyed: their ship was destroyed and they haven't restarted
	// (the game gives them a fresh day when they do).
	Destroyed bool
	// NewDay: they haven't entered on the game's day yet. An unpatched
	// game's login then fills their turns up to their ship's day.
	NewDay bool
	// WaitDays is how many more days the game keeps them out after
	// their ship was destroyed ("You must wait for 1 day(s) to get back
	// in."): 1.03d moves their next day on a day per death. 0 when they
	// may play.
	WaitDays int
}

// MaxTurns is the most turns a trader can hold: the game reads the
// word as a Pascal integer.
const MaxTurns = 32767

// PerDay is the game's turns a day in dir: what a new trader starts
// with.
func PerDay(dir string) (int, error) {
	g, err := twdata.ReadGame(dir)
	return g.TurnsPerDay, err
}

// Update finds the trader the caller plays in the game in dir and sets
// their turns to what grant makes of them, kept to 0..MaxTurns. found
// is false, and nothing is changed, if the caller has no trader: not
// made yet, or deleted as idle.
func Update(dir, caller string, grant func(Trader) int) (found bool, err error) {
	players, err := twdata.Players.ReadAll(dir)
	if err != nil {
		return false, err
	}
	rec := 0
	for i, p := range players {
		// Found by name, as the event decoder finds the caller.
		if p.Active != 0 && strings.EqualFold(strings.TrimSpace(p.BBSName), strings.TrimSpace(caller)) {
			rec = twdata.Players.First + i
			break
		}
	}
	if rec == 0 {
		return false, nil
	}
	p := players[rec-twdata.Players.First]
	ship, err := twdata.Ships.Read(dir, rec)
	if err != nil {
		return false, err
	}
	class, err := twdata.ShipClasses.Read(dir, ship.Class)
	if err != nil {
		return false, err
	}
	g, err := twdata.ReadGame(dir)
	if err != nil {
		return false, err
	}
	turns := min(max(grant(Trader{Turns: p.Turns, DayShare: class.DayShare(), PerDay: g.TurnsPerDay,
		Destroyed: p.KilledBy != 0, NewDay: p.LastOn < g.Day, WaitDays: max(p.LastOn-g.Day, 0)}), 0), MaxTurns)
	if turns == p.Turns {
		return true, nil
	}
	p.Turns = turns
	return true, twdata.Players.Write(dir, rec, p)
}
