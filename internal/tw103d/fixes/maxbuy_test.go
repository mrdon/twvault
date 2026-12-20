package fixes

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/tw103d/twdata"
)

// The hardware Max with millions of credits. At Sol, 9,000,000 credits
// are 8,100,000 after the login's tax: some 44,000 shields and 49,000
// fighters (Sol's prices move with the date, around 180 and 165). At
// the StarDock, 5,500,000 are 4,950,000: 49,500 beacons at 100. Each is
// past 32,767, so stock shows the low 16 bits, negative here. Fixed,
// the ship's room sets the Max: a Merchant Cruiser's 400 shields,
// 2,500 fighters less the 30 aboard, 50 beacons. Buying was never
// affected: 100 shields can be bought either way.
func TestHardwareMax(t *testing.T) {
	if testing.Short() {
		t.Skip("plays 1.03d sessions")
	}
	for _, c := range []struct {
		name  string
		fixed bool
		want  []string // regexps
	}{
		{"stock", false, []string{
			`per fighter +-\d+\r?\n`, `per point +-\d+\r?\n`, // the report
			`shield armor points do you want to buy \(Max -[\d,]+\)`,
			`K-3A fighters do you want to buy \(Max -[\d,]+\)`,
			`Beacons do you want \(Max -[\d,]+\)`, `You have 100 shields`}},
		{"fixed", true, []string{
			`per fighter +2470\r?\n`, `per point +400\r?\n`,
			`shield armor points do you want to buy \(Max 400\)`,
			`K-3A fighters do you want to buy \(Max 2,470\)`,
			`Beacons do you want \(Max 50\)`, `You have 100 shields`,
			`shield armor points do you want to buy \(Max 300\)`}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir, newSession := newGame(t, c.fixed)
			g, err := twdata.ReadGame(dir)
			if err != nil {
				t.Fatal(err)
			}
			rec := playerRecord(t, dir, "Thief")
			data := filepath.Join(dir, "TWDATA.DAT")
			setCredits(t, data, rec, 9_000_000)
			d := start(t, newSession())
			d.send("1\r")
			d.send("p")
			out := d.send("t") // docks and shows the report
			out += d.send("c")
			out += d.send("100\r") // buying works either way
			out += d.send("c")
			out += d.send("\r")
			out += d.send("b")
			out += d.send("\r")
			d.send("q")
			d.quit()

			// The StarDock's Hardware Emporium, landed on by moving the
			// trader there between calls.
			setWords(t, data, rec*126, map[int]int{92: g.StarDock})
			setCredits(t, data, rec, 5_500_000)
			d = start(t, newSession())
			d.send("p")
			for s := d.send("s"); !strings.Contains(lastLine(s), "<StarDock>"); s = d.send("\r") {
			}
			d.send("h")
			out += d.send("b")
			d.send("\r")
			d.send("l")
			d.send("l")
			d.quit()

			for _, w := range c.want {
				if !regexp.MustCompile(w).MatchString(out) {
					t.Errorf("want %q:\n%s", w, out)
				}
			}
		})
	}
}

// setCredits gives the trader in record rec credits, a Real at +120.
func setCredits(t *testing.T, data string, rec int, credits float64) {
	t.Helper()
	b, err := os.ReadFile(data)
	if err != nil {
		t.Fatal(err)
	}
	twdata.PutReal48(b[rec*126+120:], credits)
	if err := os.WriteFile(data, b, 0o644); err != nil {
		t.Fatal(err)
	}
}
