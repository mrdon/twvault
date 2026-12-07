package victory

import (
	"time"

	"github.com/mrdon/twvault/internal/tw103d/census"
)

// Sectors is every game's size (1.03d's is fixed), which the area win
// is a share of: for whoever shows players the targets.
const Sectors = census.Sectors

// Standing is a trader's state at a census of the game's files: what
// every win measures. Only what they own themselves counts: a
// corporation's planets and fighters count for no trader.
type Standing struct {
	Credits    int64 // aboard
	Bank       int64 // the Galactic Bank
	Experience int64
	// Treasuries are the citadel treasuries of the planets they own.
	Treasuries int64
	// Citadels are the citadel levels of the planets they own, 0 for a
	// planet without one.
	Citadels []int
	// Fighters are their fighters by sector, every mode.
	Fighters map[int]int
	// Sectors is the universe's size.
	Sectors int
	// Census and Trader are what the standing was taken from, for a win
	// that measures more than the fields above (nil in one made by
	// hand, as tests do).
	Census *census.Census
	Trader census.Player
}

// expSigned is where 1.03d's experience word turns negative: the game
// reads it as signed and resets a negative one to 0 at the next gain
// (MaxExperience), so it counts as 0 now.
const expSigned = 32_768

// StandingOf is player's standing in c.
func StandingOf(c *census.Census, p census.Player) Standing {
	exp := p.Experience
	if exp >= expSigned {
		exp = 0
	}
	s := Standing{Credits: p.Credits, Bank: p.Bank, Experience: exp,
		Fighters: map[int]int{}, Sectors: census.Sectors, Census: c, Trader: p}
	mine := census.Owner{Player: p.Index}
	for _, pl := range c.Planets {
		if pl.Owner == mine {
			s.Treasuries += pl.Treasury
			s.Citadels = append(s.Citadels, pl.Citadel)
		}
	}
	for _, f := range c.Fighters {
		if f.Owner == mine {
			s.Fighters[f.Sector] += f.Count
		}
	}
	return s
}

// Wealth is a trader's money: credits aboard, the bank, and their
// planets' treasuries.
func (s Standing) Wealth() int64 { return s.Credits + s.Bank + s.Treasuries }

// Guarded is the sectors holding at least each of the trader's fighters.
func (s Standing) Guarded(each int) int64 {
	var n int64
	for _, c := range s.Fighters {
		if c >= each {
			n++
		}
	}
	return n
}

// Day is the game day t falls on: the UTC date. Nightly maintenance
// turns the game's day over, so streaks count dates.
func Day(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Nights is the game days from one day to a later one.
func Nights(from, to time.Time) int {
	if from.IsZero() {
		return 0
	}
	return max(int(Day(to).Sub(Day(from)).Hours()/24), 0)
}
