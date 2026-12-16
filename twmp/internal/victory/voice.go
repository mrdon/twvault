package victory

import (
	"fmt"
	"github.com/mrdon/twvault/twmp/internal/textfmt"
	"strconv"
)

// What happened tells everyone of warnings and wins in the voice of the
// game's Daily Log: news of the galaxy, never where anything is.

// Bulletin is the line everyone reads for ev about who.
func Bulletin(ev Event, who string) string {
	c, ok := Lookup(ev.Target.Win)
	if !ok {
		return ""
	}
	switch ev.Kind {
	case Warn:
		return c.Warn(ev.Target, who)
	case Complete:
		// Everyone has the hold time to stop it.
		return c.Complete(ev.Target, who)
	case Surge:
		if sg, ok := c.(surger); ok {
			return sg.Surge(ev.Target, who)
		}
	case Won:
		return who + " wins by " + c.Label() + ": " + Describe(ev.Target) + "."
	}
	return ""
}

// Describe is a target in words: "1,500,000 credits, held 2 days".
func Describe(t Target) string {
	var s string
	if c, ok := Lookup(t.Win); ok {
		s = c.Describe(t)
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

// AlsoWonKind is the bulletin of a win after the game's result.
const AlsoWonKind = "also_won"

// AlsoWon is the bulletin when who meets target t in a game already
// decided: told once, it changes nothing.
func AlsoWon(t Target, who string) string {
	return who + " also meets the " + t.Win.Label() + " target: " + Describe(t) + ". The game's result stands."
}

// NoWinner is the end date's line when nobody made any progress.
const NoWinner = "Time is up. Nobody finishes ahead."

func days(n int) string { return plural(n, "day") }

func itoa(n int) string { return strconv.Itoa(n) }

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return strconv.Itoa(n) + " " + unit + "s"
}

// Credits is an amount of money with thousands separators.
func Credits(n int64) string { return Comma(n) }

// Comma writes n with thousands separators.
func Comma(n int64) string { return textfmt.Comma(n) }
