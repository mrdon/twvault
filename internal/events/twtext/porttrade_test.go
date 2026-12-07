package twtext

import (
	"encoding/json"
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// A game with the port-trade-display mode (internal/tw103d/fixes) prints
// "Jackpot, Class 5 (SBS)" where stock prints "Jackpot, Class 5". The
// fixtures are the same moves on stock and patched registered 1.03d:
// Sol, Jackpot, Sol, Crout, then the StarDock. Both decode to the same
// sector events. Only the ships passing through differ: each session
// rolls its own aliens, so the traders are left out.
func TestPortTradeDisplay(t *testing.T) {
	decode := func(file string) (out []string) {
		d := &Decoder{}
		for _, ev := range d.Turn(&events.Turn{Text: fixture(t, file)}) {
			if s, ok := ev.(*events.Sector); ok {
				s.Traders = nil
				b, _ := json.Marshal(s)
				out = append(out, string(b))
			}
		}
		return out
	}
	stock, patched := decode("103d_sector_port_trade_stock.txt"), decode("103d_sector_port_trade.txt")
	if len(stock) != 5 || len(patched) != len(stock) {
		t.Fatalf("%d sectors stock, %d patched", len(stock), len(patched))
	}
	for i := range stock {
		if stock[i] != patched[i] {
			t.Errorf("stock and patched decode differently:\n  stock %s\npatched %s", stock[i], patched[i])
		}
	}
	got := ParseSectors(fixture(t, "103d_sector_port_trade.txt"))
	for i, want := range []string{`{"name":"Sol","class":0}`, `{"name":"Jackpot","class":5,"trade":"SBS"}`,
		`{"name":"Sol","class":0}`, `{"name":"Crout","class":3,"trade":"SBB"}`,
		`{"name":"Stargate Alpha I","class":9}`} {
		jsonEq(t, "port", got[i].Port, want)
		if len(got[i].Unparsed) != 0 {
			t.Errorf("sector %d unparsed %q", got[i].Sector, got[i].Unparsed)
		}
	}
}
