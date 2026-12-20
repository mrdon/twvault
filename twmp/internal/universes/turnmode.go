package universes

import (
	"errors"
	"slices"

	"github.com/mrdon/twvault/internal/tw103d/fixes"
)

// How a game hands out turns (docs/server.md, "Rolling turns").
// TurnsClassic is 1.03d's own: a day's turns on a trader's first call
// of each day. TurnsRolling patches that refill out of the game
// (fixes.RollingTurns) and has twmp add turns as hours pass, up to a
// bank (package turns). The patch goes into the game's programs at its
// Big Bang, and taking it out or putting it in later would change the
// turns of every trader mid-game, so the mode is fixed at creation.
const (
	TurnsClassic = "classic"
	TurnsRolling = "rolling"

	DefaultBankDays   = 2
	MaxBankDays       = 3
	DefaultGrantHours = 1
)

// GrantHours are the refresh intervals a rolling game may use: turns
// come in whole blocks of this many hours.
var GrantHours = []int{1, 4, 24}

// TurnMode is a game's choice of how turns come.
type TurnMode struct {
	Mode string // TurnsClassic or TurnsRolling; "" is classic
	// BankDays caps a trader's turns at this many days' worth of their
	// ship; GrantHours is the refresh interval. Rolling games only, but
	// kept (at their defaults) for any game.
	BankDays   int
	GrantHours int
}

// ClassicTurns is the default: 1.03d as it shipped.
func ClassicTurns() TurnMode {
	return TurnMode{Mode: TurnsClassic, BankDays: DefaultBankDays, GrantHours: DefaultGrantHours}
}

// Rolling reports whether twmp grants the game's turns.
func (m TurnMode) Rolling() bool { return m.Mode == TurnsRolling }

// ErrBadTurns: not a choice the form offers.
var ErrBadTurns = errors.New("choose classic or rolling turns, a bank of 1 to 3 days and a refresh of 1, 4 or 24 hours")

// ErrRollingDay: a rolling game's day ends at midnight. Its turns don't
// come in days, so there is no "everyone's done" to wait for.
var ErrRollingDay = errors.New("a game with rolling turns ends its day at midnight")

// Check validates the mode, filling in the defaults of an empty one.
func (m *TurnMode) Check() error {
	if m.Mode == "" {
		m.Mode = TurnsClassic
	}
	if m.BankDays == 0 {
		m.BankDays = DefaultBankDays
	}
	if m.GrantHours == 0 {
		m.GrantHours = DefaultGrantHours
	}
	if m.Mode != TurnsClassic && m.Mode != TurnsRolling || m.BankDays < 1 || m.BankDays > MaxBankDays ||
		!slices.Contains(GrantHours, m.GrantHours) {
		return ErrBadTurns
	}
	return nil
}

// patches are the fixes IDs the mode patches into the game, besides the
// chosen bug fixes.
func (m TurnMode) patches() []string {
	if m.Rolling() {
		return []string{fixes.RollingTurns}
	}
	return nil
}

// patches are the fixes IDs to patch into the game: the chosen bug
// fixes, then the modes', then the chosen backports.
func (s Spec) patches() []string {
	ids := append(s.Fixes[:len(s.Fixes):len(s.Fixes)], s.Turns.patches()...)
	if s.PortTrades {
		ids = append(ids, fixes.PortTrade)
	}
	return append(ids, s.Backports...)
}

// Backports are the later versions' behaviours patched into the game
// (fixes.Backport), fixed once it is made like the modes.
func (u *Universe) Backports() []fixes.Fix {
	var out []fixes.Fix
	for _, id := range u.Fixes {
		if f, ok := fixes.Lookup(id); ok && f.Kind == fixes.Backport {
			out = append(out, f)
		}
	}
	return out
}

// PortTrades reports whether the game's sector displays show what each
// port buys and sells, "Class 2 (BSB)" (fixes.PortTrade). Like the turn
// mode it is patched in at the Big Bang and fixed after; the universe's
// fixes keep it.
func (u *Universe) PortTrades() bool { return slices.Contains(u.Fixes, fixes.PortTrade) }

// LastSteal reports whether the game remembers where a thief last
// stole, as 2.0 does (fixes.LastSteal): Kelvin Helper plans steals by it.
func (u *Universe) LastSteal() bool { return slices.Contains(u.Fixes, fixes.LastSteal) }
