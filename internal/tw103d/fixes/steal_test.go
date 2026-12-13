package fixes

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/tw103d/ships"
)

// The holds bug by Enter, which takes every empty hold: AEDIT's fix
// (the prompt cut to two digits) left it open, so steal-holds fixes the
// fine instead. Stock ships hold at most 250, too few to wrap, but a
// universe's ship classes may hold more: here 400 empty holds, Enter at
// the equipment port, and a bust (the first try is). 400*90 = 36,000
// wraps to -29,536 on stock, a fine of -29 holds; fixed it is 36. And
// fixed, a typed 999 is read whole and fines 89 (89,910).
func TestStealFines(t *testing.T) {
	if testing.Short() {
		t.Skip("plays 1.03d sessions")
	}
	for _, c := range []struct {
		name  string
		fixed bool
		keys  string
		want  string
	}{
		{"stock enter", false, "\r", "fines you -29 Cargo Holds"},
		{"fixed enter", true, "\r", "fines you 36 Cargo Holds"},
		{"fixed 999", true, "999\r", "fines you 89 Cargo Holds"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir, newSession := newGame(t, c.fixed)
			// A sysop's edits between sessions: every class may hold 900,
			// and Thief, at the Jackpot port, has 400 empty holds.
			st, err := ships.ReadStats(dir)
			if err != nil {
				t.Fatal(err)
			}
			for i := range st {
				st[i].MaxHolds = 900
			}
			if err := ships.WriteStats(dir, st); err != nil {
				t.Fatal(err)
			}
			rec := playerRecord(t, dir, "Thief")
			setWords(t, filepath.Join(dir, "TWDATA.DAT"), rec*126, map[int]int{
				88: 500, 92: 4, 96: 400, 98: 0, 100: 0, 102: 0, 116: -500,
			})
			d := start(t, newSession())
			out := d.steal(c.keys)
			if !strings.Contains(out, c.want) {
				t.Errorf("want %q:\n%s", c.want, out)
			}
			if n := strings.TrimSpace(c.keys); n != "" && !echoed(out, n) {
				t.Errorf("the prompt didn't read %s:\n%s", n, out)
			}
			d.quit()
		})
	}
}
