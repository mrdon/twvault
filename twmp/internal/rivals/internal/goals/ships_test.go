package goals

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// catalogue is part of 1.03d's Shipyards: cost, holds, moves a day.
var catalogue = []events.ShipSpec{
	{Number: 1, Class: "Merchant Cruiser", Cost: 26300, MinHolds: 20, MaxHolds: 75, MovesPerDay: 250},
	{Number: 6, Class: "Colonial Transport", Cost: 54400, MinHolds: 40, MaxHolds: 250, MovesPerDay: 146},
	{Number: 8, Class: "Merchant Freighter", Cost: 36200, MinHolds: 30, MaxHolds: 60, MovesPerDay: 375},
	{Number: 15, Class: "Taurean Mule", Cost: 53600, MinHolds: 40, MaxHolds: 150, MovesPerDay: 208},
}

func shipWorld(ship string, credits int64) *world.World {
	w := world.New()
	w.Ships = map[int]events.ShipSpec{}
	for _, s := range catalogue {
		w.Ships[s.Number] = s
	}
	w.Status.ShipType = ship
	w.Status.Credits = &credits
	return w
}

// A merchant trades its Cruiser for the fast Freighter, not the big
// Transport: ports fill too few holds a dock for the Transport's to pay.
func TestNextShipPrefersMoves(t *testing.T) {
	s, ok := NextShip(shipWorld("Atomo Ind Merchant Cruiser", 200000), merchant)
	if !ok || s.Class != "Merchant Freighter" {
		t.Fatalf("next ship = %q %v, want Merchant Freighter", s.Class, ok)
	}
	if _, ok := NextShip(shipWorld("Murene Merchant Freighter", 200000), merchant); ok {
		t.Fatal("a Freighter should be the last ship")
	}
	if !BestShip(shipWorld("Murene Merchant Freighter", 0), merchant) {
		t.Fatal("BestShip: a Freighter is the best merchant ship")
	}
}
