package fixes

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const guardsSaw = "You realize the guards saw you last time!"

// The last-steal backport on 1.03d's pre-made universe, with every bug
// fix too: Thief, evil and experienced enough that a one-hold steal
// fails 2% of the time, steals at the Jackpot port (sector 4), then at
// sector 7's, then at 4 again: each succeeds, as in 2.0, since another
// port came between. A second steal at 4 straight after is busted with
// 2.0's message. A new call forgets, as 2.0 did, and a rob counts as
// the steal it follows. A steal that is busted by chance spoils the
// play, so it is played again, up to three times.
func TestLastStealInGame(t *testing.T) {
	if testing.Short() {
		t.Skip("plays 1.03d sessions")
	}
	for try := 1; ; try++ {
		if playLastSteal(t) {
			return
		}
		if try == 3 {
			t.Fatal("busted by chance three times")
		}
	}
}

// playLastSteal plays it once; false if a steal that should have
// worked was busted by chance.
func playLastSteal(t *testing.T) bool {
	dir, newSession := newGame(t, false)
	if err := Apply(dir, slices.Concat(IDs(), []string{LastSteal})); err != nil {
		t.Fatal(err)
	}
	rec := playerRecord(t, dir, "Thief")
	setWords(t, filepath.Join(dir, "TWDATA.DAT"), rec*126, map[int]int{
		88: 500, 92: 4, 96: 250, 98: 0, 100: 0, 102: 0, 116: -500, 118: 2000,
	})
	d := start(t, newSession())
	// lucky steals one hold of product (1-3) and reports whether it
	// worked.
	lucky := func(at, product string) bool {
		t.Helper()
		d.send("p")
		d.send("r")
		d.send("\r")
		d.send("s")
		if out := d.send(product); !strings.Contains(out, "to swipe?") {
			t.Fatalf("no steal prompt at %s:\n%s", at, out)
		}
		out := d.send("1\r")
		if strings.Contains(out, guardsSaw) || strings.Contains(out, "aren't that many") {
			t.Fatalf("steal at %s:\n%s", at, out)
		}
		if !strings.Contains(out, "Success!") {
			t.Logf("busted by chance at %s; playing again:\n%s", at, out)
			return false
		}
		return true
	}
	move := func(sectors ...string) {
		t.Helper()
		for _, s := range sectors {
			d.send(s + "\r")
		}
	}
	if !lucky("4", "3") {
		return false
	}
	move("1", "7")
	if !lucky("7", "1") {
		return false
	}
	move("1", "4")
	if !lucky("4, back from 7", "3") {
		return false
	}
	// The check comes before the steal's menu.
	d.send("p")
	d.send("r")
	d.send("\r")
	if out := d.send("s"); !strings.Contains(out, guardsSaw) || !strings.Contains(out, "Busted") {
		t.Fatalf("a second steal at 4 wasn't busted with %q:\n%s", guardsSaw, out)
	}
	d.quit()

	d = start(t, newSession())
	if !lucky("4, in a new call", "3") {
		return false
	}
	// And before the rob's.
	d.send("p")
	d.send("r")
	d.send("\r")
	if out := d.send("r"); !strings.Contains(out, guardsSaw) {
		t.Fatalf("robbing after the steal wasn't busted with %q:\n%s", guardsSaw, out)
	}
	d.quit()
	return true
}
