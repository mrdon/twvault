package world

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// A holo scan shows the port next door but not its warps: a pair with
// it is offered as unsure by SeenPairs, never by Pairs.
func TestHoloPairUnsure(t *testing.T) {
	w := New()
	w.Apply(events.TypeStatus, []byte(`{"type":"status","sector":11}`))
	w.Apply(events.TypeSector, []byte(`{"type":"sector","sector":11,"warps":[12],"port":{"name":"A","class":3,"trade":"SBB"}}`))
	w.Apply(events.TypeScan, []byte(`{"type":"scan","kind":"holo","sectors":[{"sector":12,"port":{"name":"B","class":1,"trade":"BBS"}}]}`))
	if got := w.Pairs(); len(got) != 0 {
		t.Fatalf("Pairs %+v", got)
	}
	got := w.SeenPairs()
	if len(got) != 1 || got[0] != (Pair{Buy: 11, Sell: 12, Product: "fuel_ore", Back: "equipment", Unsure: true}) {
		t.Fatalf("SeenPairs %+v", got)
	}
	if w.WarpsKnown(11) != WarpsAll || w.WarpsKnown(12) != WarpsNone || !containsInt(w.Links[11], 12) {
		t.Fatalf("warps known: %v %v links %v", w.WarpsKnown(11), w.WarpsKnown(12), w.Links)
	}
	// Seen up close, one way only: no pair at all.
	w.Apply(events.TypeSector, []byte(`{"type":"sector","sector":12,"warps":[13],"port":{"name":"B","class":1,"trade":"BBS"}}`))
	if got := w.SeenPairs(); len(got) != 0 {
		t.Fatalf("one-way SeenPairs %+v", got)
	}
}

func containsInt(xs []int, x int) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}
