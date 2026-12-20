package fixes

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"github.com/mrdon/twvault/internal/tw103d/logintax"
	"github.com/mrdon/twvault/internal/tw103d/twdata"
)

// The real program has the stock rate and message, takes the patch on
// top of every patch set, and goes back to byte for byte what it was.
func TestLoginTaxOnProgram(t *testing.T) {
	dir := installed(t)
	if p, err := ReadLoginTax(dir); err != nil || p != StockLoginTax {
		t.Fatalf("the stock program's tax: %d, %v", p, err)
	}
	var all []string
	for _, f := range catalogue() {
		all = append(all, f.ID)
	}
	if err := Apply(dir, all); err != nil {
		t.Fatal(err)
	}
	before := read(t, dir)["TW2002.EXE"]
	for p := 0; p <= MaxLoginTax; p++ {
		if err := SetLoginTax(dir, p); err != nil {
			t.Fatal(err)
		}
		if got, err := ReadLoginTax(dir); err != nil || got != p {
			t.Fatalf("set %d%%, read %d, %v", p, got, err)
		}
	}
	if err := SetLoginTax(dir, StockLoginTax); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(read(t, dir)["TW2002.EXE"], before) {
		t.Error("back to the stock tax changed the program")
	}
	if err := SetLoginTax(dir, MaxLoginTax+1); err == nil {
		t.Error("100% accepted")
	}
	b := bytes.Clone(before)
	b[logintax.RateAt] ^= 0xff
	if err := os.WriteFile(filepath.Join(dir, "TW2002.EXE"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SetLoginTax(dir, 5); !errors.Is(err, ErrNotStock) {
		t.Errorf("foreign bytes: %v", err)
	}
}

// No patch set touches the constants, so a game can have both.
func TestTaxClearOfPatchSets(t *testing.T) {
	for _, f := range catalogue() {
		for _, p := range append(f.patches, f.upgrades...) {
			file, from, to := p.span()
			if file == "TW2002.EXE" && from < logintax.TextAt+logintax.TextStock && to > logintax.RateAt {
				t.Errorf("%s patches %#x-%#x, in the tax constants", f.ID, from, to)
			}
		}
	}
}

var taxedRE = regexp.MustCompile(`taxed ([\d,]+) credits \((\d+)%\)`)

// The tax, played: a good trader with 100,000 credits aboard logs in
// and pays the patched share, told the patched percent.
func TestLoginTaxInGame(t *testing.T) {
	if testing.Short() {
		t.Skip("plays 1.03d sessions")
	}
	dir, session := newGame(t, false)
	data := filepath.Join(dir, "TWDATA.DAT")
	rec := playerRecord(t, dir, "Thief") * 126
	for _, c := range []struct {
		percent int
		taxed   string
	}{{StockLoginTax, "10,000"}, {5, "5,000"}, {25, "25,000"}, {0, "0"}} {
		if err := SetLoginTax(dir, c.percent); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(data)
		if err != nil {
			t.Fatal(err)
		}
		twdata.PutReal48(b[rec+120:], 100000)
		b[rec+116], b[rec+117] = 0, 0 // alignment 0: taxed
		if err := os.WriteFile(data, b, 0o644); err != nil {
			t.Fatal(err)
		}
		d := start(t, session())
		m := taxedRE.FindStringSubmatch(ansiRE.ReplaceAllString(d.out.String(), ""))
		d.quit()
		if m == nil || m[1] != c.taxed || m[2] != strconv.Itoa(c.percent) {
			t.Errorf("%d%%: tax line %q, want %s credits", c.percent, m, c.taxed)
		}
		b, _ = os.ReadFile(data)
		want := 100000 - float64(100000*c.percent/100)
		if got := twdata.Real48(b[rec+120:]); got != want {
			t.Errorf("%d%%: %v credits after, want %v", c.percent, got, want)
		}
	}
}
