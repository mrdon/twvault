package web

import (
	"strconv"
	"strings"

	"github.com/mrdon/twvault/twmp/internal/presets"
	"github.com/mrdon/twvault/twmp/internal/textfmt"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// gameRules is the one line a veteran picks a game by in Browse games:
// turns a day (a rolling game's rate and bank), the edit it started
// from, how many add-ons, and whether helpers are allowed, e.g. "250
// turns a day · World War II · 2 add-ons · Helpers allowed". Add-ons
// are counted, not named: their names are long, and the game page lists
// them.
func gameRules(u *universes.Universe) string {
	turns := turnsPerDay(u.Settings)
	parts := []string{textfmt.Comma(turns) + " turns a day"}
	if turns == 1 {
		parts[0] = "1 turn a day"
	}
	if r := rollingLine(u); r != "" {
		parts[0] = r
	}
	if p, ok := presets.Lookup(u.Preset); ok {
		parts = append(parts, p.Name)
	}
	if n := len(u.Mods); n > 0 {
		parts = append(parts, plural(n, "add-on"))
	}
	switch {
	case u.AllowAssist && u.AllowHelpers:
		parts = append(parts, "Helpers allowed")
	case u.AllowAssist:
		parts = append(parts, "Kelvin Helper allowed")
	case u.AllowHelpers:
		parts = append(parts, "Period helpers allowed")
	}
	return strings.Join(parts, " · ")
}

// gameWins is the wins line in Browse games, so a player can see how
// the game is won before joining, e.g. "To win in 30 days: Most
// experience · Planet bases · Area of control". The targets are on the
// game page and the invite. Empty for a game made before wins.
func gameWins(u *universes.Universe) string {
	if u.Victory == nil {
		return ""
	}
	if len(u.Victory.Targets) == 0 {
		if u.Victory.Endless {
			return "No end date, no win set"
		}
		return "Lasts " + strconv.Itoa(u.Victory.Days) + " days played, no win set"
	}
	var wins []string
	for _, t := range u.Victory.Targets {
		wins = append(wins, t.Win.Label())
	}
	if u.Victory.Endless {
		return "To win, no end date: " + strings.Join(wins, " · ")
	}
	return "To win in " + strconv.Itoa(u.Victory.Days) + " days played: " + strings.Join(wins, " · ")
}
