package assist

import (
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

func TestSeenText(t *testing.T) {
	now := time.Date(2026, 12, 6, 15, 0, 0, 0, time.Local)
	today := now
	at := func(d time.Duration) int64 { return now.Add(-d).Unix() }
	for _, c := range []struct {
		name, date string
		at         int64
		want       string
	}{
		{"just now", "2026-12-06", at(30 * time.Second), "Seen just now"},
		{"minutes", "2026-12-06", at(25 * time.Minute), "Seen today, 25 minutes ago"},
		{"hours", "2026-12-06", at(2*time.Hour + 10*time.Minute), "Seen today, 2 hours ago"},
		{"one hour", "2026-12-06", at(time.Hour), "Seen today, 1 hour ago"},
		{"today, time unknown", "2026-12-06", 0, "Seen today"},
		{"yesterday", "2026-12-05", at(20 * time.Hour), "Seen yesterday"},
		{"days", "2026-12-03", at(3 * 24 * time.Hour), "Seen 3 days ago"},
		// The game day decides the days, whatever the clock says.
		{"days by date", "2026-12-01", 0, "Seen 5 days ago"},
		{"clock only", "", at(48 * time.Hour), "Seen 2 days ago"},
		{"undated", "", 0, "Seen earlier"},
	} {
		if got := seenText(c.date, c.at, today, now); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestTradeWords(t *testing.T) {
	for trade, want := range map[string]string{
		"BSS": "Buys fuel ore · Sells organics, equipment",
		"SBS": "Buys organics · Sells fuel ore, equipment",
		"BBB": "Buys fuel ore, organics, equipment",
		"SSS": "Sells fuel ore, organics, equipment",
	} {
		if got := tradeWords(trade); got != want {
			t.Errorf("%s: %q, want %q", trade, got, want)
		}
	}
}

// Lines from real 1.03d sessions (rivals/world/testdata/day_shipyard.jsonl;
// Sol from replays/testdata/103d_fed_deploy.events.jsonl). warpsOnly is the
// shape the computer's inter-sector warps give (docs/events.md, sector).
const (
	amberDisplay = `{"v":1,"type":"sector","seq":5,"source":"text","sector":948,"cluster":"uncharted space","port":{"name":"Amber","class":5,"trade":"SBS"},"warps":[204,715,946]}`
	amberReport  = `{"v":1,"type":"port","seq":177,"source":"text","sector":948,"name":"Amber","class":5,"products":[{"product":"fuel_ore","status":"selling","amount":2140,"percent":100,"on_board":0},{"product":"organics","status":"buying","amount":1337,"percent":68,"on_board":0},{"product":"equipment","status":"selling","amount":1726,"percent":74,"on_board":0}]}`
	stardock     = `{"v":1,"t":757,"type":"sector","seq":126,"source":"text","sector":593,"cluster":"The Federation","unexplored":true,"beacon":"FedSpace, FedLaw Enforced","port":{"name":"Stargate Alpha I","class":9},"warps":[230,87,380,96,423,712]}`
	sol          = `{"beacon":"FedSpace, FedLaw Enforced","cluster":"The Federation","planets":[{"class":"M","name":"Terra"}],"port":{"class":0,"name":"Sol"},"sector":1,"seq":6,"source":"text","type":"sector","unexplored":true,"v":1,"warps":[2,3,4,5,6,7]}`
	empty        = `{"v":1,"type":"sector","seq":13,"source":"text","sector":346,"cluster":"Tarterus","unexplored":true,"warps":[715,981,255]}`
	warpsOnly    = `{"v":1,"type":"sector","seq":20,"source":"text","sector":948,"warps":[204,715,946]}`
)

func apply(w *world.World, lines ...string) {
	for _, l := range lines {
		typ := "sector"
		if l == amberReport {
			typ = "port"
		}
		w.Apply(typ, []byte(l))
	}
}

func TestPortViewNeverDocked(t *testing.T) {
	w := world.New()
	apply(w, amberDisplay)
	p := portView(w, nil, time.Now())
	if p == nil || p.Name != "Amber" || p.Class != 5 || p.Kind != "" {
		t.Fatalf("port %+v", p)
	}
	if p.Trades != "Buys organics · Sells fuel ore, equipment" || p.Products != nil || p.Seen != "Not docked yet" {
		t.Fatalf("port %+v", p)
	}
}

func TestPortViewReport(t *testing.T) {
	now := time.Now()
	w := world.New()
	w.Date = now.Add(-3 * 24 * time.Hour)
	apply(w, amberDisplay, amberReport)
	w.Date = now // three days on, back in the sector
	apply(w, empty, amberDisplay)
	p := portView(w, map[int]int64{948: now.Add(-3 * 24 * time.Hour).Unix()}, now)
	want := []PortProduct{{"Fuel Ore", "Selling", 2140, 100}, {"Organics", "Buying", 1337, 68}, {"Equipment", "Selling", 1726, 74}}
	if p == nil || len(p.Products) != 3 {
		t.Fatalf("port %+v", p)
	}
	for i := range want {
		if p.Products[i] != want[i] {
			t.Errorf("product %d: %+v, want %+v", i, p.Products[i], want[i])
		}
	}
	if p.Seen != "Seen 3 days ago" {
		t.Errorf("seen %q", p.Seen)
	}
	// The computer's warps for the sector replace its display, port and
	// all; what the player knows of the port stays.
	apply(w, warpsOnly)
	if p := portView(w, nil, now); p == nil || p.Name != "Amber" || len(p.Products) != 3 {
		t.Fatalf("after warps only: %+v", p)
	}
}

func TestPortViewSpecial(t *testing.T) {
	w := world.New()
	apply(w, stardock)
	if p := portView(w, nil, time.Now()); p == nil || p.Name != "Stargate Alpha I" || p.Kind != "StarDock" ||
		p.Trades != "" || p.Products != nil || p.Seen != "" {
		t.Fatalf("stardock %+v", p)
	}
	apply(w, sol)
	if p := portView(w, nil, time.Now()); p == nil || p.Name != "Sol" || p.Class != 0 || p.Kind != "Special" || p.Seen != "" {
		t.Fatalf("sol %+v", p)
	}
}

func TestPortViewNone(t *testing.T) {
	w := world.New()
	if p := portView(w, nil, time.Now()); p != nil {
		t.Fatalf("no sector: %+v", p)
	}
	apply(w, amberDisplay, empty)
	if p := portView(w, nil, time.Now()); p != nil {
		t.Fatalf("empty sector: %+v", p)
	}
}
