package world

import (
	"testing"
	"time"
)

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
