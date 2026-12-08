package universes

import "testing"

// The bar only moves forward through the messages a Big Bang gives, in
// the order it gives them.
func TestBangStep(t *testing.T) {
	order := []struct{ status, detail string }{
		{StatusNew, ""},
		{StatusBanging, "Starting the Big Bang..."},
		{StatusBanging, "Installing TradeWars 2002 v1.03d (registered)..."},
		{StatusBanging, "Setting up a new game (first run only)..."},
		{StatusBanging, "Running daily maintenance..."},
		{StatusBanging, "Installing Some Add-on..."},
		{StatusBanging, "Running Some Add-on..."},
		{StatusBanging, savingStatus},
		{StatusReady, ""},
	}
	last := -1
	for _, o := range order {
		n := BangStep(o.status, o.detail)
		if n < last || n > BangSteps {
			t.Errorf("%s %q: step %d after %d", o.status, o.detail, n, last)
		}
		last = n
	}
	if last != BangSteps {
		t.Errorf("ready is step %d, want %d", last, BangSteps)
	}
}
