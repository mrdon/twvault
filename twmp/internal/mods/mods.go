// Package mods lists the period sysop add-ons a universe's owner can
// pick: twvault's mod registry for 1.03d. The Big Bang installs the
// chosen ones into the universe, and the engine runs them in nightly
// maintenance and after each session, as a sysop's batch file did.
package mods

import (
	"github.com/mrdon/twvault/internal/game"
)

// Version is the game the add-ons are for.
const Version = "1.03d"

// Mod is one add-on.
type Mod struct {
	Key    string // stable id stored on the universe, e.g. "twbank"
	Name   string
	Blurb  string // one plain line
	Author string
	Year   int
	URL    string   // the original download
	Not    []string // names of add-ons it can't be used with
}

// Catalog is the set of add-ons on offer.
type Catalog interface {
	List() []Mod
	Lookup(key string) (Mod, bool)
	// Check reports whether the add-ons can be used together.
	Check(keys []string) error
}

// Registry is twvault's add-ons for 1.03d.
var Registry Catalog = registry{}

type registry struct{}

func (registry) List() []Mod {
	v, err := game.Lookup(Version)
	if err != nil {
		return nil
	}
	var out []Mod
	for _, m := range game.ModsFor(v) {
		out = append(out, fromGame(m))
	}
	return out
}

func (registry) Lookup(key string) (Mod, bool) {
	m, err := game.LookupMod(key)
	if err != nil {
		return Mod{}, false
	}
	return fromGame(m), true
}

func (registry) Check(keys []string) error {
	v, err := game.Lookup(Version)
	if err != nil {
		return err
	}
	_, err = game.CheckMods(v, keys)
	return err
}

func fromGame(m game.Mod) Mod {
	out := Mod{Key: m.ID, Name: m.Name, Blurb: m.Desc, Author: m.Author, Year: m.Year, URL: m.URL}
	for _, id := range m.Conflicts {
		if c, err := game.LookupMod(id); err == nil {
			out.Not = append(out.Not, c.Name)
		}
	}
	return out
}
