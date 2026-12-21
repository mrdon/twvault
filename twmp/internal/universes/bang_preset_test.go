package universes_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/mrdon/twvault/internal/tw103d/fixes"
	"github.com/mrdon/twvault/internal/tw103d/ships"
	"github.com/mrdon/twvault/twmp/internal/blob"
	"github.com/mrdon/twvault/twmp/internal/presets"
	"github.com/mrdon/twvault/twmp/internal/snapshot"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// A themed preset renames ships and takes a non-stock login tax, and
// both patch TW2002.EXE: renaming refuses a program that isn't stock,
// so it must come before the tax.
func TestRealBangThemedPreset(t *testing.T) {
	if testing.Short() {
		t.Skip("runs BIGBANG on the emulator")
	}
	p, ok := presets.Lookup("ww2")
	if !ok {
		t.Fatal("no ww2 preset")
	}
	tax := p.Settings.Get("login_tax")
	if len(p.ShipNames.Changed()) == 0 || tax == fixes.StockLoginTax {
		t.Fatalf("ww2 should rename ships and change the login tax: names %v, tax %d", p.ShipNames, tax)
	}
	ctx := context.Background()
	store := blob.FS{Dir: t.TempDir()}
	bases := &snapshot.Bases{Dir: t.TempDir(), Blobs: store}
	edits := universes.Edits{Settings: p.Settings, Ships: universes.Ships{Stats: p.ShipStats, Names: p.ShipNames},
		Fixes: fixes.IDs()}
	data, err := universes.Bang(ctx, bases, t.TempDir(), edits, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "restored")
	if err := snapshot.Restore(ctx, &snapshot.Bases{Dir: t.TempDir(), Blobs: store}, data, out); err != nil {
		t.Fatal(err)
	}
	names, err := ships.Names(out)
	if err != nil {
		t.Fatal(err)
	}
	for c, n := range p.ShipNames.Changed() {
		if names[c] != n {
			t.Errorf("ship class %d is %q, want %q", c, names[c], n)
		}
	}
	if got, err := fixes.ReadLoginTax(out); err != nil || got != tax {
		t.Errorf("login tax %d%%, %v; want %d%%", got, err, tax)
	}
}
