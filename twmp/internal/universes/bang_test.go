package universes_test

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/tw103d/fixes"
	"github.com/mrdon/twvault/internal/tw103d/settings"
	"github.com/mrdon/twvault/internal/tw103d/ships"
	"github.com/mrdon/twvault/twmp/internal/blob"
	"github.com/mrdon/twvault/twmp/internal/snapshot"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// The real Big Bang: BIGBANG and EXTERN on the emulator, then the
// settings, packed as a snapshot of the pristine install. Restoring it
// elsewhere gives the game directory back byte for byte, and so does a
// snapshot taken after another day's maintenance.
func TestRealBang(t *testing.T) {
	if testing.Short() {
		t.Skip("runs BIGBANG on the emulator")
	}
	ctx := context.Background()
	store := blob.FS{Dir: t.TempDir()}
	bases := &snapshot.Bases{Dir: t.TempDir(), Blobs: store}
	want := settings.Values{"turns_per_day": 150, "initial_credits": 5000, "show_stardock": 1, "ferrengi_move": 12}
	var msgs []string
	work := t.TempDir()
	data, err := universes.Bang(ctx, bases, work, universes.Edits{Settings: want}, func(m string) { msgs = append(msgs, m) })
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) == 0 {
		t.Error("no progress messages")
	}
	gameDir := filepath.Join(work, universes.Version)
	t.Logf("initial snapshot: %d bytes", len(data))
	if len(data) > 60<<10 {
		t.Errorf("initial snapshot is %d bytes; the install crept in?", len(data))
	}

	// Restore with an empty cache, as a fresh server would.
	fresh := &snapshot.Bases{Dir: t.TempDir(), Blobs: store}
	out := filepath.Join(t.TempDir(), "restored")
	if err := snapshot.Restore(ctx, fresh, data, out); err != nil {
		t.Fatal(err)
	}
	sameTree(t, gameDir, out)
	// Set in CalendarYear from its first run: the night it ran is on that date.
	if y := game.GameNow(out).Year(); y != universes.CalendarYear {
		t.Errorf("restored game's year %d, want %d", y, universes.CalendarYear)
	}
	if !game.MaintainedToday(out) {
		t.Error("the Big Bang's night isn't on the game's date")
	}
	got, err := settings.Read(out)
	if err != nil {
		t.Fatal("no TWDATA.DAT in the snapshot:", err)
	}
	for k, n := range want {
		if got[k] != n {
			t.Errorf("%s = %d, want %d", k, got[k], n)
		}
	}

	v, _ := game.Lookup(universes.Version)
	s := &game.Session{Version: v, GameDir: gameDir, Caller: game.Caller{Name: "twmp", Node: 1}}
	if err := s.NextDay(func(string) {}); err != nil {
		t.Fatal(err)
	}
	base, err := bases.Ensure(ctx, universes.Version)
	if err != nil {
		t.Fatal(err)
	}
	later, err := snapshot.Pack(gameDir, base)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("snapshot a day later: %d bytes", len(later))
	out2 := filepath.Join(t.TempDir(), "restored")
	if err := snapshot.Restore(ctx, fresh, later, out2); err != nil {
		t.Fatal(err)
	}
	sameTree(t, gameDir, out2)
}

// sameTree fails t unless a and b hold the same files and directories,
// byte for byte and with the same dates, leaving out twvault's lock
// files.
func sameTree(t *testing.T, a, b string) {
	t.Helper()
	ta, tb := readTree(t, a), readTree(t, b)
	for n, x := range ta {
		if y, ok := tb[n]; !ok {
			t.Errorf("%s: missing after restore", n)
		} else if !bytes.Equal(x, y) {
			t.Errorf("%s: differs after restore", n)
		} else if x != nil && modTime(t, filepath.Join(a, n)) != modTime(t, filepath.Join(b, n)) {
			t.Errorf("%s: dated %d after restore, want %d", n, modTime(t, filepath.Join(b, n)), modTime(t, filepath.Join(a, n)))
		}
	}
	for n := range tb {
		if _, ok := ta[n]; !ok {
			t.Errorf("%s: extra after restore", n)
		}
	}
	if len(ta) < 50 {
		t.Errorf("only %d entries in %s", len(ta), a)
	}
}

// modTime is p's date, to the second (as snapshots keep it).
func modTime(t *testing.T, p string) int64 {
	t.Helper()
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return fi.ModTime().Unix()
}

// readTree maps each name under dir to its contents (nil for a
// directory).
func readTree(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir || strings.HasPrefix(d.Name(), ".tw-lock") {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		if d.IsDir() {
			out[rel] = nil
			return nil
		}
		b, err := os.ReadFile(p)
		out[rel] = b
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Ship edits, bug fixes, a mode and port regeneration patch the game
// programs, so the snapshot
// carries the universe's own copies and a restore runs exactly those.
func TestRealBangShips(t *testing.T) {
	if testing.Short() {
		t.Skip("runs BIGBANG on the emulator")
	}
	ctx := context.Background()
	store := blob.FS{Dir: t.TempDir()}
	bases := &snapshot.Bases{Dir: t.TempDir(), Blobs: store}
	// The WWII edit's AT-6 Texan in the Merchant Cruiser's slot, at half
	// price: prices scale after the stats are set.
	stats := ships.StockClasses()
	stats[1].ComputerCost, stats[1].InitHolds, stats[1].MaxFighters, stats[1].MaxAttack = 20300, 30, 4000, 1250
	stats[2].TransWarp = true
	edits := universes.Edits{Settings: settings.Values{"turns_per_day": 150, "port_regen": 15, "port_regen_days": 4},
		Ships: universes.Ships{Stats: &stats, PricePercent: 50, Names: ships.Renames{0: "*** Parachute ***", 1: "AT-6 Texan"}},
		Fixes: append(fixes.IDs(), fixes.PortTrade, fixes.SingleStep)}
	data, err := universes.Bang(ctx, bases, t.TempDir(), edits, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("snapshot with ship edits: %d bytes", len(data))
	out := filepath.Join(t.TempDir(), "restored")
	if err := snapshot.Restore(ctx, &snapshot.Bases{Dir: t.TempDir(), Blobs: store}, data, out); err != nil {
		t.Fatal(err)
	}
	got, err := ships.ReadStats(out)
	if err != nil {
		t.Fatal("no SHIPSTAT.DAT:", err)
	}
	mc, stock := got[1], ships.Stock()
	if p := mc.Price(); p != 20650 {
		t.Errorf("half-price AT-6 Texan costs %d, want half of 41,300", p)
	}
	if mc.InitHolds != 30 || mc.MaxFighters != 4000 || mc.MaxAttack != 1250 || mc.MaxHolds != 75 {
		t.Errorf("AT-6 Texan stats %+v", mc)
	}
	if !got[2].TransWarp || mc.TurnsPerWarp != stock[1].TurnsPerWarp {
		t.Errorf("TransWarp %v, turns per warp %v", got[2].TransWarp, mc.TurnsPerWarp)
	}
	names, err := ships.Names(out)
	if err != nil {
		t.Fatal(err)
	}
	if names[0] != "*** Parachute ***" || names[1] != "AT-6 Texan" || names[2] != "Scout Marauder" {
		t.Errorf("ship names %q", names)
	}
	if got, err := fixes.Applied(out); err != nil || !slices.Equal(got, edits.Fixes) {
		t.Errorf("bug fixes, modes and backports %v, %v", got, err)
	}
	if r, err := fixes.ReadPortRegen(out); err != nil || r != (fixes.PortRegen{Percent: 15, Days: 4}) {
		t.Errorf("port regeneration %+v, %v", r, err)
	}
}

// Add-ons chosen at creation are installed by the Big Bang, carried in
// the snapshot, and run in the restored universe's nightly maintenance.
func TestRealBangMods(t *testing.T) {
	if testing.Short() {
		t.Skip("runs BIGBANG on the emulator")
	}
	ctx := context.Background()
	store := blob.FS{Dir: t.TempDir()}
	bases := &snapshot.Bases{Dir: t.TempDir(), Blobs: store}
	data, err := universes.Bang(ctx, bases, t.TempDir(), universes.Edits{Mods: []string{"roamsd", "meteor"}}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("snapshot with two add-ons: %d bytes", len(data))
	out := filepath.Join(t.TempDir(), "restored")
	if err := snapshot.Restore(ctx, &snapshot.Bases{Dir: t.TempDir(), Blobs: store}, data, out); err != nil {
		t.Fatal(err)
	}
	enabled, err := game.EnabledMods(out)
	if err != nil || len(enabled) != 2 {
		t.Fatalf("enabled add-ons %v (%v)", enabled, err)
	}
	v, _ := game.Lookup(universes.Version)
	s := &game.Session{Version: v, GameDir: out, Caller: game.Caller{Name: "twmp", Node: 1}}
	if err := s.NextDay(func(string) {}); err != nil {
		t.Fatal(err)
	}
	if log, _ := os.ReadFile(filepath.Join(out, "TWGAME.LOG")); !bytes.Contains(log, []byte("A meteor shower hits in Sector")) {
		t.Error("the meteor add-on didn't run in nightly maintenance")
	}
}
