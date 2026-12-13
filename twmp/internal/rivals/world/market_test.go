package world

import (
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/tw103d/fixes"
)

// The game's own regrowth: faster ports regrow faster, and a port
// stops growing at the game's day cap.
func TestStockRegrowth(t *testing.T) {
	w := New()
	w.Date = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	pi := &PortInfo{Sector: 5, Trade: "SBB"}
	w.Ports[5] = pi
	w.report(pi, []events.Product{{Product: "fuel_ore", Amount: 200, Percent: 10}})
	w.Date = w.Date.AddDate(0, 0, 6)
	for _, c := range []struct {
		r    fixes.PortRegen
		want int
	}{
		{fixes.PortRegen{}, 40},                      // unset: 1.03d's 5% a day
		{fixes.PortRegen{Percent: 10, Days: 10}, 70}, // 10% a day
		{fixes.PortRegen{Percent: 10, Days: 3}, 40},  // 3 days' worth
		{fixes.PortRegen{Percent: 0, Days: 10}, 10},  // never
	} {
		w.Regrowth = c.r
		if s := w.Stock(5, "fuel_ore"); s.Percent != c.want {
			t.Errorf("%+v: %d%%, want %d%%", c.r, s.Percent, c.want)
		}
	}
}

// A port's report is dated and learns the port's capacity; a trade
// there takes its units off; days later the stock has regrown.
func TestStock(t *testing.T) {
	w := New()
	w.Date = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	w.Apply("sector", []byte(`{"type":"sector","sector":7,"port":{"name":"A","class":2,"trade":"SBB"},"warps":[8]}`))
	w.Apply("port", []byte(`{"type":"port","sector":7,"products":[
		{"product":"fuel_ore","status":"selling","amount":1000,"percent":50,"on_board":0},
		{"product":"organics","status":"buying","amount":300,"percent":100,"on_board":40},
		{"product":"equipment","status":"buying","amount":2000,"percent":100,"on_board":0}]}`))
	if s := w.Stock(7, "fuel_ore"); s.Amount != 1000 || s.Percent != 50 || !s.Known {
		t.Errorf("fuel ore: %+v", s)
	}
	if w.Cargo("organics") != 40 {
		t.Errorf("organics aboard: %d", w.Cargo("organics"))
	}
	w.Apply("trade", []byte(`{"type":"trade","step":"done","product":"fuel_ore","side":"buy","quantity":200,"price":2000}`))
	w.Apply("trade", []byte(`{"type":"trade","step":"done","product":"organics","side":"sell","quantity":40,"price":2000}`))
	if s := w.Stock(7, "fuel_ore"); s.Amount != 800 || s.Percent != 40 {
		t.Errorf("after buying 200: %+v", s)
	}
	if w.Cargo("fuel_ore") != 200 || w.Cargo("organics") != 0 {
		t.Errorf("cargo: %+v", *w.Status.Cargo)
	}
	if !w.ReportedToday(7) {
		t.Error("report not from today")
	}
	w.Date = w.Date.AddDate(0, 0, 4) // 4 days at 5% of 2000 a day
	if s := w.Stock(7, "fuel_ore"); s.Amount != 1200 || s.Percent != 60 || w.ReportedToday(7) {
		t.Errorf("4 days on: %+v", s)
	}
	if s := w.Stock(9, "fuel_ore"); s.Known || s.Percent != 100 {
		t.Errorf("unreported port: %+v", s)
	}
	if !w.Sells(7, "fuel_ore") || !w.Buys(7, "organics") || w.Buys(7, "fuel_ore") {
		t.Error("trade string misread")
	}
}

// A unit pays most between full ports and little between drained ones.
func TestMargin(t *testing.T) {
	if full, empty := Margin("equipment", 100, 100), Margin("equipment", 10, 10); full <= 4*empty {
		t.Errorf("equipment margin full %d, drained %d", full, empty)
	}
	if Margin("fuel_ore", 100, 100) >= Margin("equipment", 100, 100) {
		t.Error("fuel ore pays as well as equipment")
	}
}

// Others' trading between two reports is learned as a draw, and the
// forecast regrows the port by less.
func TestDrawFromReports(t *testing.T) {
	w := New()
	w.Date = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	pi := &PortInfo{Sector: 5, Trade: "SBB"}
	w.Ports[5] = pi
	w.report(pi, []events.Product{{Product: "fuel_ore", Amount: 1000, Percent: 50}})
	w.Date = w.Date.AddDate(0, 0, 2)
	// Two days' regrowth would make 60%; others left it at 50%.
	w.report(pi, []events.Product{{Product: "fuel_ore", Amount: 1000, Percent: 50}})
	if got := pi.Draw["fuel_ore"]; got != 25 {
		t.Fatalf("draw %d, want 25 (half of 5%% a day, in tenths)", got)
	}
	w.Date = w.Date.AddDate(0, 0, 4)
	// 50% + 4 days × (5% - 2.5%) = 60%.
	if s := w.Stock(5, "fuel_ore"); s.Percent != 60 || s.Amount != 1200 {
		t.Fatalf("stock %+v, want 60%% and 1200", s)
	}
}
