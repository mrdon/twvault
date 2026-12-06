package goals

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// marketWorld is two ports: 1 (class 1, BBS) and 2 (class 4,
// SSB), with the stocks given, a 60-hold ship and plenty of credits.
func marketWorld(p1, p2 []events.Product) *world.World {
	w := world.New()
	holds, credits := 60, int64(1_000_000)
	w.Status.Holds, w.Status.Credits = &holds, &credits
	w.Ports[1] = &world.PortInfo{Sector: 1, Trade: "BBS", Report: p1}
	w.Ports[2] = &world.PortInfo{Sector: 2, Trade: "SSB", Report: p2}
	return w
}

// A leg fills the holds best margin first, and once the best product
// runs down to the floor fills the rest with the next: a pair whose
// equipment is drained still carries a full load.
func TestLegMixesProducts(t *testing.T) {
	w := marketWorld(
		[]events.Product{{Product: "fuel_ore", Amount: 2000, Percent: 100}, {Product: "organics", Amount: 2000, Percent: 100}, {Product: "equipment", Amount: 400, Percent: 40}},
		[]events.Product{{Product: "fuel_ore", Amount: 2000, Percent: 100}, {Product: "organics", Amount: 2000, Percent: 100}, {Product: "equipment", Amount: 2000, Percent: 100}})
	lots, units, worth, _ := leg(w, 1, 2, 60, 1<<40)
	// Equipment has 100 units above 30% at port 1: all 60 go to it.
	if len(lots) != 1 || lots[0].Product != "equipment" || units != 60 || worth == 0 {
		t.Fatalf("lots %+v units %d worth %d", lots, units, worth)
	}
	// Port 1's equipment at 32%: 20 units above the floor, and port 1
	// sells nothing else port 2 buys.
	w.Ports[1].Report[2] = events.Product{Product: "equipment", Amount: 320, Percent: 32}
	if _, units, _, _ := leg(w, 1, 2, 60, 1<<40); units != 20 {
		t.Fatalf("units %d, want 20", units)
	}
	// The way back mixes fuel ore and organics, organics first.
	lots, units, _, _ = leg(w, 2, 1, 60, 1<<40)
	if units != 60 || len(lots) != 1 || lots[0].Product != "organics" {
		t.Fatalf("back lots %+v units %d", lots, units)
	}
	// Organics down to 32% (40 above the floor) still pay most a
	// unit; fuel ore fills the other 20 holds.
	w.Ports[2].Report[1] = events.Product{Product: "organics", Amount: 640, Percent: 32}
	lots, units, _, _ = leg(w, 2, 1, 60, 1<<40)
	if units != 60 || len(lots) != 2 || lots[0] != (lot{"organics", 40, 35, 40}) || lots[1].Product != "fuel_ore" || lots[1].Units != 20 {
		t.Fatalf("mixed back lots %+v units %d", lots, units)
	}
}
