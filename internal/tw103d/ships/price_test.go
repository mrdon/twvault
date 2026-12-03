package ships

import "testing"

// A price keeps the split's proportions; a cost over 16 bits spills into
// the others so the price survives.
func TestSetPrice(t *testing.T) {
	stock := StockClasses()
	var c ClassStats
	if err := c.SetPrice(52600, stock[1]); err != nil {
		t.Fatal(err)
	}
	if c.Price() != 52600 || c.HoldCost != 20000 || c.DriveCost != 2000 {
		t.Errorf("Merchant Cruiser doubled = %+v", c)
	}
	if err := c.SetPrice(100800, stock[3]); err != nil || c.Price() != 100800 {
		t.Fatalf("Missile Frigate = %+v (%v)", c, err)
	}
	for _, n := range []int{c.HoldCost, c.DriveCost, c.ComputerCost, c.HullCost} {
		if n > MaxStat {
			t.Errorf("cost %d over 16 bits", n)
		}
	}
	if err := c.SetPrice(MaxPrice+1, stock[9]); err == nil {
		t.Error("a price over MaxPrice was taken")
	}
	if err := c.SetPrice(500, ClassStats{}); err != nil || c.HullCost != 500 {
		t.Errorf("no split = %+v (%v)", c, err)
	}
}
