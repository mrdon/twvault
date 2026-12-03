package universes

import (
	"fmt"

	"github.com/mrdon/twvault/internal/tw103d/ships"
)

// Ships are a universe's ship class edits, applied at its Big Bang. The
// zero value changes nothing.
type Ships struct {
	// Stats replace every class's stats in SHIPSTAT.DAT (a data file, as
	// a sysop edited it); nil keeps BIGBANG's. Turns per warp isn't in
	// them and stays as BIGBANG sets it.
	Stats *[ships.Classes]ships.ClassStats `json:"stats,omitempty"`
	// PricePercent scales every class's price. It applies after Stats,
	// to whichever costs the classes end up with, so a preset's prices
	// can be made cheaper the same way stock ones can. 0 or 100 leaves
	// prices alone.
	PricePercent int `json:"price_percent,omitempty"`
	// Names renames classes by number. Unlike every other edit it
	// patches the universe's copy of the game programs; the form fills
	// it in only from a preset that renames ships.
	Names ships.Renames `json:"names,omitempty"`
}

// Patched reports whether the universe runs patched game programs.
func (s Ships) Patched() bool { return len(s.Names.Changed()) > 0 }

// Check validates the edits.
func (s Ships) Check() error {
	if p := s.PricePercent; p != 0 && (p < 10 || p > 100) {
		return fmt.Errorf("ship prices must be 10 to 100 percent of normal")
	}
	if s.Stats != nil {
		for c, cs := range s.Stats {
			if err := cs.Check(); err != nil {
				return fmt.Errorf("%s: %w", ships.StockNames[c], err)
			}
		}
	}
	return s.Names.Check()
}

// StatsChanged reports, per class, the stats that differ from a fresh
// game's.
func (s Ships) StatsChanged() map[int][]ships.StatField {
	if s.Stats == nil {
		return nil
	}
	out := map[int][]ships.StatField{}
	stock := ships.StockClasses()
	for c := range s.Stats {
		for _, f := range ships.StatFields {
			got, was := s.Stats[c], stock[c]
			if f.Bool && *f.Flag(&got) != *f.Flag(&was) || !f.Bool && *f.Int(&got) != *f.Int(&was) {
				out[c] = append(out[c], f)
			}
		}
	}
	return out
}

// apply makes the edits in a set-up game directory.
func (s Ships) apply(gameDir string) error {
	scale := s.PricePercent != 0 && s.PricePercent != 100
	if s.Stats != nil || scale {
		all, err := ships.ReadStats(gameDir)
		if err != nil {
			return err
		}
		if s.Stats != nil {
			for c := range all {
				all[c].SetClass(s.Stats[c])
			}
		}
		if scale {
			if err := ships.ScalePrices(&all, s.PricePercent); err != nil {
				return err
			}
		}
		if err := ships.WriteStats(gameDir, all); err != nil {
			return err
		}
	}
	return ships.PatchNames(gameDir, s.Names)
}
