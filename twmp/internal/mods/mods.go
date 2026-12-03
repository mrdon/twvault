// Package mods lists the period sysop add-ons a universe's owner can
// pick. twmp only records the choice for now; nothing runs them yet.
//
// TODO: replace Stub with a Catalog backed by twvault's mod registry in
// internal/game once it lands (it is being built on another branch), and
// run the chosen mods in nightly maintenance there. Keep the keys: they
// are stored on universes.
package mods

// Mod is one add-on.
type Mod struct {
	Key   string // stable id stored on the universe, e.g. "twbank"
	Name  string
	Blurb string // one plain line
}

// Catalog is the set of add-ons on offer.
type Catalog interface {
	List() []Mod
	Lookup(key string) (Mod, bool)
}

// Stub is a fixed list until the engine registry exists.
var Stub Catalog = list{
	{Key: "roamsd", Name: "Roaming Stardock", Blurb: "The StarDock moves to a new sector now and then."},
	{Key: "twbank", Name: "Galactic Bank", Blurb: "A bank that pays nightly interest on savings."},
	{Key: "crystal", Name: "Crystalline Entity", Blurb: "Something drifts between planets at night, feeding on colonists."},
	{Key: "romulan", Name: "Romulan", Blurb: "Sela and her WarBird hunt traders, set loose each night."},
	{Key: "tweve", Name: "TW Events", Blurb: "Random events: windfalls, plagues, black holes and supernovas."},
}

type list []Mod

func (l list) List() []Mod { return append([]Mod(nil), l...) }

func (l list) Lookup(key string) (Mod, bool) {
	for _, m := range l {
		if m.Key == key {
			return m, true
		}
	}
	return Mod{}, false
}
