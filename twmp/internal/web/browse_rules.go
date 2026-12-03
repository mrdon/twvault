package web

import (
	"strconv"
	"strings"

	"github.com/mrdon/twvault/internal/tw103d/settings"
	"github.com/mrdon/twvault/twmp/internal/presets"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// gameRules is the one line a veteran picks a game by in Browse games:
// turns a day, the edit it started from, how many add-ons, and whether
// helpers are allowed, e.g. "250 turns a day · World War II · 2 add-ons
// · Helpers allowed". Add-ons are counted, not named: their names are
// long, and the game page lists them.
func gameRules(u *universes.Universe) string {
	turns, ok := u.Settings["turns_per_day"]
	if !ok {
		turns = settings.Defaults()["turns_per_day"]
	}
	parts := []string{thousands(turns) + " turns a day"}
	if turns == 1 {
		parts[0] = "1 turn a day"
	}
	if p, ok := presets.Lookup(u.Preset); ok {
		parts = append(parts, p.Name)
	}
	if n := len(u.Mods); n > 0 {
		parts = append(parts, plural(n, "add-on"))
	}
	if u.AllowHelpers {
		parts = append(parts, "Helpers allowed")
	}
	return strings.Join(parts, " · ")
}

// thousands writes n with thousands separators: 9,999.
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0 && s[i-1] != '-'; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
