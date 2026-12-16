package world

import "github.com/mrdon/twvault/internal/events"

// The rival's own status as its displays showed it, and what is read
// from it: turns (capped for this play), credits and the bank.

func (w *World) merge(s *events.Status) {
	st := &w.Status
	if s.Trader != "" {
		st.Trader = s.Trader
	}
	if s.Ship != "" {
		st.Ship, st.ShipType = s.Ship, s.ShipType
	}
	set(&st.Sector, s.Sector)
	set(&st.Turns, s.Turns)
	set(&st.Credits, s.Credits)
	set(&st.Holds, s.Holds)
	set(&st.HoldsEmpty, s.HoldsEmpty)
	set(&st.Colonists, s.Colonists)
	set(&st.Fighters, s.Fighters)
	set(&st.Shields, s.Shields)
	set(&st.Alignment, s.Alignment)
	set(&st.Experience, s.Experience)
	set(&st.Corp, s.Corp) // only the ship's info shows it: the last shown stands
	if s.Cargo != nil {
		st.Cargo = s.Cargo
	}
	if s.Gear != nil {
		st.Gear = s.Gear
	}
	if s.ShipLimits != nil {
		st.ShipLimits = s.ShipLimits
	}
	if s.Sector != nil {
		w.Here = *s.Sector
	}
}

func set[T any](dst **T, src *T) {
	if src != nil {
		v := *src
		*dst = &v
	}
}

func (w *World) bank(b *events.Bank) {
	switch {
	case b.Balance != nil:
		w.Bank = *b.Balance
	case b.Amount != nil && b.Action == "deposit":
		w.Bank += *b.Amount
	case b.Amount != nil && b.Action == "withdraw":
		w.Bank -= *b.Amount
	}
}

// Wealth is the credits aboard and in the bank.
func (w *World) Wealth() int64 { return w.Credits() + w.Bank }

// StartDay marks the day's starting turns and credits, once the status
// after login is known.
func (w *World) StartDay() {
	set(&w.TurnsAtLogin, w.Status.Turns)
	set(&w.CreditsAtLogin, w.Status.Credits)
}

// TurnsUsed is the turns spent since StartDay.
func (w *World) TurnsUsed() int {
	if w.TurnsAtLogin == nil || w.Status.Turns == nil {
		return 0
	}
	return *w.TurnsAtLogin - *w.Status.Turns
}

// Turns is the turns left to plan with, -1 if unknown: the game's, or
// fewer when this play is capped (Cap). Rivals play a day in slices
// around the human's turns, and the human plays as soon as a slice
// ends, so a slice's end is a night's end: parking, cloaking and
// banking all key off this count.
func (w *World) Turns() int {
	if w.Status.Turns == nil {
		return -1
	}
	t := *w.Status.Turns
	if w.Cap > 0 && w.TurnsAtLogin != nil {
		t = min(t, max(0, w.Cap-w.TurnsUsed()))
	}
	return t
}

// GameTurns is the turns the game has left for the rival today, -1 if
// unknown, whatever this play's Cap.
func (w *World) GameTurns() int {
	if w.Status.Turns == nil {
		return -1
	}
	return *w.Status.Turns
}

// Credits is the credits aboard, 0 if unknown.
func (w *World) Credits() int64 {
	if w.Status.Credits == nil {
		return 0
	}
	return *w.Status.Credits
}
