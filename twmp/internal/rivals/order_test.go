package rivals

import (
	"testing"
	"time"
)

// Over any n days in a row, each slot plays in each place once.
func TestOrderRotates(t *testing.T) {
	for _, n := range []int{1, 2, 3, 5} {
		date := time.Date(2026, 12, 6, 0, 0, 0, 0, time.Local)
		places := make([][]int, n) // places[slot][place]: days there
		for i := range places {
			places[i] = make([]int, n)
		}
		for range n {
			o := Order(n, date)
			if len(o) != n {
				t.Fatalf("n %d: order %v", n, o)
			}
			for place, slot := range o {
				places[slot][place]++
			}
			date = date.AddDate(0, 0, 1)
		}
		for slot, ps := range places {
			for place, days := range ps {
				if days != 1 {
					t.Errorf("n %d: slot %d played place %d on %d days of %d", n, slot, place, days, n)
				}
			}
		}
	}
	if Order(0, time.Now()) != nil {
		t.Error("no rivals: no order")
	}
}

// The ledger counts the login tax and tolls from the notices.
func TestLedger(t *testing.T) {
	var l ledger
	for _, line := range []string{
		`{"type":"notice","kind":"taxed","count":12000}`,
		`{"type":"notice","kind":"toll_paid","sector":12,"who":"Krell","count":500}`,
		`{"type":"notice","kind":"toll_paid","sector":13,"who":"Krell","count":250}`,
		`{"type":"notice","kind":"robbed","sector":13,"count":9000}`,
	} {
		l.apply("notice", []byte(line))
	}
	if l.Taxed != 12000 || l.Tolls != 750 {
		t.Errorf("ledger %+v, want taxed 12000, tolls 750", l)
	}
}
