package game

import "testing"

func TestNaturalLess(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"TradeWars 2 v6.10", "TradeWars 2 v10.0", true},
		{"TradeWars 2 v10.0", "TradeWars 2 v10.20", true},
		{"TradeWars 2 v10.20", "TradeWars 2 v11.14", true},
		{"TradeWars 2002 v1.03", "TradeWars 2002 v1.03d", true},
		{"TradeWars 2002 v2.0 wide beta A", "TradeWars 2002 v2.0 wide beta A patch 1", true},
		{"Yankee Trader v3.6", "Yankee Trader v3.10", true},
		{"b", "a", false},
	} {
		if got := naturalLess(c.a, c.b); got != c.want {
			t.Errorf("naturalLess(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
