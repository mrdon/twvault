package universes

import (
	"fmt"

	"github.com/mrdon/twvault/internal/tw103d/ships"
)

// Ships are a universe's ship class edits, applied at its Big Bang. The
// zero value changes nothing.
type Ships struct {
	// PricePercent scales every class's price (SHIPSTAT.DAT, a data
	// file, as a sysop edited it). 0 or 100 leaves prices alone.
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
	return s.Names.Check()
}

// apply makes the edits in a set-up game directory.
func (s Ships) apply(gameDir string) error {
	if p := s.PricePercent; p != 0 && p != 100 {
		all, err := ships.ReadStats(gameDir)
		if err != nil {
			return err
		}
		if err := ships.ScalePrices(&all, p); err != nil {
			return err
		}
		if err := ships.WriteStats(gameDir, all); err != nil {
			return err
		}
	}
	return ships.PatchNames(gameDir, s.Names)
}
