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
}

// offered is the catalogue: only each program's latest release, since
// a player gains nothing from an older one.
var offered = []Helper{
	{Key: "twhelp", Release: "twhelp88",
		Blurb:   "Maps the universe as you fly and finds trade pairs and routes.",
		Connect: "Pick data file 1, then press a key at its menu to call the game. /? shows its commands; /q quits it."},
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

func fill(h Helper) (Helper, bool) {
	g, err := h.Game()
	if err != nil {
		return Helper{}, false
	}
	h.Name, h.Author, h.Year = g.Name, g.Author, g.Year
	return h, true
}
