package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/tw103d/fixes"
	"github.com/mrdon/twvault/internal/tw103d/twdata"
)

// The war tax stays while the Ferrengi hold Ferrengal, ends the night a
// trader holds it, and is told in the daily log once.
func TestModWarTax(t *testing.T) {
	s := modGame(t)
	enable(t, s, "wartax")
	if err := fixes.SetLoginTax(s.GameDir, 5); err != nil {
		t.Fatal(err)
	}
	data := readTW(t, s, twdata.DataFile)
	at := ferrengalAt()
	if name := twdata.PString(data.b[at:]); name != "Ferrengal" || data.int(at+twdata.PlanetOwner) != ferrengiOwner {
		t.Fatalf("planet %d is %q, owner %d", ferrengal, name, data.int(at+twdata.PlanetOwner))
	}
	nightly(t, s)
	if tax, _ := fixes.ReadLoginTax(s.GameDir); tax != 5 {
		t.Fatalf("Ferrengi still hold Ferrengal, tax %d%%", tax)
	}

	// Trader 2, Kirk, takes it.
	data.b[2*twdata.RecordSize] = 4
	copy(data.b[2*twdata.RecordSize+1:], "Kirk")
	data.put(at+twdata.PlanetOwner, 2)
	data.write(s, twdata.DataFile)
	nightly(t, s)
	nightly(t, s)
	if tax, _ := fixes.ReadLoginTax(s.GameDir); tax != 0 {
		t.Errorf("Ferrengal taken, tax %d%%", tax)
	}
	news, _ := os.ReadFile(filepath.Join(s.GameDir, newsFile))
	if n := strings.Count(string(news), "has fallen to ~1Kirk~5. The Federation ends its war tax!\r\n"); n != 1 {
		t.Errorf("news told %d times:\n%s", n, news)
	}
}
