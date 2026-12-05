package victory

import (
	"fmt"
	"strconv"
)

// What happened tells everyone of warnings and wins in the voice of the
// game's Daily Log: news of the galaxy, never where anything is.

// Bulletin is the line everyone reads for ev about who.
func Bulletin(ev Event, who string) string {
	t := ev.Target
	switch ev.Kind {
	case Warn:
		switch t.Win {
		case Money:
			return "Galactic Bank auditors report " + who + "'s fortune nearing " + Credits(t.Amount) + " credits."
		case Experience:
			return "Federation records show " + who + " closing in on " + Comma(t.Amount) + " experience points."
		case Bases:
			return "Long-range sensors report " + who + "'s fortifications nearing completion."
		case Area:
			return "Fleet observers report " + who + "'s fighters spreading across much of the galaxy."
		}
	case Complete:
		// Everyone has the hold time to stop it.
		switch t.Win {
		case Money:
			return fmt.Sprintf("Galactic Bank auditors report %s's fortune past %s credits. If it lasts %s, %s wins.",
				who, Credits(t.Amount), days(t.Hold), who)
		case Experience:
			return fmt.Sprintf("Federation records show %s past %s experience points. If it lasts %s, %s wins.",
				who, Comma(t.Amount), days(t.Hold), who)
		case Area:
			return fmt.Sprintf("Fleet observers report %s's fighters guarding %d%% of the galaxy. If they hold %s, %s wins.",
				who, t.Amount, days(t.Hold), who)
		}
		return fmt.Sprintf("Long-range sensors report %s's fortifications complete. If they stand %s, %s wins.",
			who, days(t.Hold), who)
	case Won:
		return who + " wins by " + t.Win.Label() + ": " + Describe(t) + "."
	}
	return ""
}

// Describe is a target in words: "1,500,000 credits".
func Describe(t Target) string {
	var s string
	switch t.Win {
	case Money:
		s = Credits(t.Amount) + " credits"
	case Experience:
		s = Comma(t.Amount) + " experience points"
	case Bases:
		s = plural(int(t.Amount), "planet") + " with level " + strconv.Itoa(t.Level) + " citadels"
	case Area:
		s = fmt.Sprintf("fighters in %d%% of sectors, at least %s in each", t.Amount, Comma(int64(t.Fighters)))
	}
	if t.Hold > 0 {
		s += ", held " + days(t.Hold)
	}
	return s
}

// Settled is the end date's line: who finished ahead, and how far.
func Settled(who string, p Progress) string {
	pct := int(p.Share * 100)
	return fmt.Sprintf("Time is up. %s finishes ahead, %d%% of the way to %s.", who, pct, p.Win.Label())
}

// NoWinner is the end date's line when nobody made any progress.
const NoWinner = "Time is up. Nobody finishes ahead."

func days(n int) string { return plural(n, "day") }

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return strconv.Itoa(n) + " " + unit + "s"
}

// Credits is an amount of money with thousands separators.
func Credits(n int64) string { return Comma(n) }

// Comma writes n with thousands separators.
func Comma(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := ""
	if n < 0 {
		neg, s = "-", s[1:]
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return neg + s
}
