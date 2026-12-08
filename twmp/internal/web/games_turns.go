package web

import (
	"math"
	"net/url"
	"strconv"

	"github.com/mrdon/twvault/twmp/internal/universes"
)

// The new-game form's turns: classic (a day's turns each day, as 1.03d
// shipped) or rolling, with its bank and refresh interval. The
// mode is fixed once the game is made (universes.TurnMode).

// turnsForm fills the form's Turns section.
type turnsForm struct {
	universes.TurnMode
	Banks   []int
	Hours   []int
	DayEnds string // when a classic game's day ends
}

func newTurnsForm(m universes.TurnMode) turnsForm {
	if m.Mode == "" {
		m = universes.ClassicTurns()
	}
	f := turnsForm{TurnMode: m, Hours: universes.GrantHours, DayEnds: universes.DayAllDone}
	for d := 1; d <= universes.MaxBankDays; d++ {
		f.Banks = append(f.Banks, d)
	}
	return f
}

// turnsFromForm reads the section; a form without it (older pages,
// scripts) makes a classic game. Numbers out of range are left for
// TurnMode.Check to refuse with the rest of the game.
func turnsFromForm(form url.Values) (universes.TurnMode, string) {
	m := universes.ClassicTurns()
	if form.Has("turn_mode") {
		m.Mode = form.Get("turn_mode")
	}
	for _, f := range []struct {
		key string
		n   *int
	}{{"bank_days", &m.BankDays}, {"grant_hours", &m.GrantHours}} {
		if !form.Has(f.key) {
			continue
		}
		n, err := strconv.Atoi(form.Get(f.key))
		if err != nil {
			return m, "Choose a bank and a refresh for rolling turns."
		}
		*f.n = n
	}
	return m, ""
}

// rollingLine is how Browse games, the invite and the game page sum up
// a rolling game's turns for a Merchant Cruiser, e.g. "Rolling turns:
// 10/hour, bank 2 days"; "" for a classic game.
func rollingLine(u *universes.Universe) string {
	m := u.Turns
	if !m.Rolling() {
		return ""
	}
	per := float64(turnsPerDay(u.Settings)) * float64(m.GrantHours) / 24
	var rate string
	switch m.GrantHours {
	case 1:
		rate = amount(per) + "/hour"
	case 24:
		rate = amount(per) + "/day"
	default:
		rate = amount(per) + " every " + strconv.Itoa(m.GrantHours) + " hours"
	}
	return "Rolling turns: " + rate + ", bank " + plural(m.BankDays, "day")
}

// amount is a number of turns as a person would say it: whole from 10
// up, to a tenth below.
func amount(v float64) string {
	if v >= 10 {
		return strconv.Itoa(int(math.Round(v)))
	}
	return strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64)
}

// dayEndsFromForm reads when the day ends. A new game's day ends when
// every player is done unless the creator picks midnight, which a
// rolling game always has.
func dayEndsFromForm(form url.Values, m universes.TurnMode) string {
	if m.Rolling() {
		return universes.DayAtMidnight
	}
	if form.Get("day_ends") == universes.DayAtMidnight {
		return universes.DayAtMidnight
	}
	return universes.DayAllDone
}
