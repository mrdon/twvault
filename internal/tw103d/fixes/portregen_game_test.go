package fixes

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/game"
)

// Port records in TWDATA.DAT (docs/tw103d-edits.md, "Port
// regeneration"): port N at 145026 + N*126, N being the word at +96 of
// the sector record.
const (
	portBase    = 145026
	sectorBase  = 19026
	portStamp   = 86  // day of the last regrowth, days since 1988-01-01
	portMinute  = 114 // minute of that day
	portHeld    = 88  // ore, organics, equipment: three words
	portProduct = 94  // their productivity: three words
)

// The port regeneration patch, played: the trader goes to the port in
// sector 4. Between calls the port is drained and its stamp put n days
// back at the current minute; docking regrows it, and the game writes
// the record back. Each product should hold productivity * min(n, Days)
// * Percent/10, at most 10 times productivity.
func TestPortRegenInGame(t *testing.T) {
	if testing.Short() {
		t.Skip("plays 1.03d sessions")
	}
	dir, session := newGame(t, false)
	data := filepath.Join(dir, "TWDATA.DAT")
	b, err := os.ReadFile(data)
	if err != nil {
		t.Fatal(err)
	}
	port := int(binary.LittleEndian.Uint16(b[sectorBase+4*126+96:]))
	at := portBase + port*126
	var prod [3]int
	for i := range prod {
		prod[i] = int(binary.LittleEndian.Uint16(b[at+portProduct+2*i:]))
	}
	// Go to Jackpot (sector 4, class 5), and dock once so the port's
	// stamp is the game's today.
	d := start(t, session())
	d.send("1\r")
	d.send("4\r")
	d.quit()
	dock(t, session)
	b, _ = os.ReadFile(data)
	today := int(binary.LittleEndian.Uint16(b[at+portStamp:]))
	if name := string(b[at+1 : at+1+int(b[at])]); name != "Jackpot" {
		t.Fatalf("sector 4's port is %q", name)
	}

	for _, c := range []struct {
		r    PortRegen
		days int
	}{
		{StockPortRegen, 2},
		{StockPortRegen, 12}, // capped at 10
		{PortRegen{10, 10}, 3},
		{PortRegen{20, 10}, 2},
		{PortRegen{100, 10}, 1}, // full in a day
		{PortRegen{0, 10}, 5},
		{PortRegen{10, 3}, 6}, // capped at 3
	} {
		if err := SetPortRegen(dir, c.r); err != nil {
			t.Fatal(err)
		}
		now := time.Now()
		words := map[int]int{portStamp: today - c.days, portMinute: now.Hour()*60 + now.Minute()}
		for i := range 3 {
			words[portHeld+2*i] = 0
		}
		setWords(t, data, at, words)
		dock(t, session)
		b, _ := os.ReadFile(data)
		for i, p := range prod {
			got := int(binary.LittleEndian.Uint16(b[at+portHeld+2*i:]))
			want := min(p*min(c.days, c.r.Days)*c.r.Percent/10, 10*p)
			// The minute or so between the stamp and the docking adds a
			// little.
			if got < want || got > want+1 {
				t.Errorf("%v after %d days: product %d holds %d, want %d", c.r, c.days, i, got, want)
			}
		}
	}
}

// dock calls, docks at the port in the trader's sector and leaves
// without trading.
func dock(t *testing.T, session func() *game.Session) {
	t.Helper()
	d := start(t, session())
	d.send("p")
	out := d.send("t")
	for i := 0; !strings.HasPrefix(lastLine(out), "Command ["); i++ {
		if i == 5 {
			t.Fatalf("no way out of the port:\n%s", out)
		}
		out = d.send("0\r")
	}
	d.quit()
}
