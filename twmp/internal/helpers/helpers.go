// Package helpers lists the period helper programs players may play
// through: DOS terminals such as Trade Wars Helper that sat on the
// caller's PC between them and the modem. twvault ships and runs them
// (game.Helper); this is the product's choice of which to offer.
//
// A universe stores a helper's Key, not twvault's release ID, so a
// player's choice follows the helper to a newer release when twvault
// ships one: change Release here. Offering another helper is one more
// entry in offered.
package helpers

import (
	"strings"

	"github.com/mrdon/twvault/internal/game"
)

// Version is the game the helpers are offered for.
const Version = "1.03d"

// Helper is one helper on offer.
type Helper struct {
	Key     string // stable id stored per player, e.g. "twhelp"
	Release string // twvault's helper ID (game.LookupHelper)
	Name    string
	Author  string
	Year    int
	Blurb   string // one plain line
	// Connect says how to reach the game from the helper: the player
	// starts at their PC, and the game answers once the helper calls.
	Connect string
	// Keys are its most used commands, shown beside the terminal.
	Keys []Key
}

// Key is one of a helper's commands and what it does.
type Key struct{ Keys, Does string }

// offered is the catalogue: only each program's latest release, since
// a player gains nothing from an older one.
var offered = []Helper{
	{Key: "twhelp", Release: "twhelp88",
		Blurb:   "Maps the universe as you fly and finds trade pairs and routes.",
		Connect: "It calls the game as it starts. /? shows its commands; /q quits it.",
		// From its COMMANDS.TXT.
		Keys: []Key{
			{"/?", "All commands"},
			{"/t", "Trade at this port"},
			{"/x", "Nearest cross-trading pairs"},
			{"/p", "Nearest ports of a class"},
			{"/a", "Adjacent sectors, three deep"},
			{"/u", "Nearest unexplored sectors"},
			{"/e", "Move to the nearest unexplored sector"},
			{"/23g", "Go to sector 23"},
			{"/23d", "Path to sector 23"},
			{"Space", "Stop a running command at the next Command prompt"},
			{"/q", "Quit the helper; the game carries on"},
		}},
}

// List returns the helpers on offer, with twvault's names for them.
func List() []Helper {
	out := make([]Helper, 0, len(offered))
	for _, h := range offered {
		if h, ok := fill(h); ok {
			out = append(out, h)
		}
	}
	return out
}

// None is stored when a player chooses to play without a helper.
const None = "none"

// Chosen is the helper key a player's stored choice stands for ("" for
// none, which is a direct call). A player who hasn't chosen ("") gets
// Kelvin Helper, the built-in one, on a direct call when the game allows
// it (builtin); otherwise the first period helper on offer, so a game
// that allows helpers plays through one unless the player opts out.
func Chosen(stored string, builtin bool) string {
	switch stored {
	case None:
		return ""
	case "":
		if l := List(); len(l) > 0 && !builtin {
			return l[0].Key
		}
		return ""
	}
	return stored
}

// Lookup finds a helper by Key.
func Lookup(key string) (Helper, bool) {
	for _, h := range offered {
		if h.Key == key {
			return fill(h)
		}
	}
	return Helper{}, false
}

// Game is the twvault helper to run.
func (h Helper) Game() (game.Helper, error) { return game.LookupHelper(h.Release) }

// DataFile is the base name of a helper's data file for the game named
// name: its first eight letters and digits, as DOS allows, or KELVIN if
// that leaves nothing usable.
func DataFile(name string) string {
	var b strings.Builder
	for _, c := range strings.ToUpper(name) {
		if b.Len() == 8 {
			break
		}
		if c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			b.WriteRune(c)
		}
	}
	if !game.ValidDataFile(b.String()) {
		return "KELVIN"
	}
	return b.String()
}

func fill(h Helper) (Helper, bool) {
	g, err := h.Game()
	if err != nil {
		return Helper{}, false
	}
	h.Name, h.Author, h.Year = g.Name, g.Author, g.Year
	return h, true
}
