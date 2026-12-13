package tw103d

import "testing"

// Steals replayed against captured sessions. Stock 1.03d's swipe prompt
// reads three digits; twvault's steal-holds fix (as first written) cut
// it to two. Until the session has seen which, a count of three digits
// is typed without Enter to see the echo.
func TestReplayStealCount(t *testing.T) {
	for _, c := range []struct {
		name, capture, args string
		start               int64
	}{
		// Enter: the port's 883 on dock covers the 250 empty holds.
		{"max, enough stock", "103d_steal_enter_default.jsonl", `{"product":"equipment","count":"max"}`, 6},
		// "150" echoes whole (the stock game), then Enter.
		{"typed, field fits", "103d_steal_typed_full.jsonl", `{"product":"organics","count":150}`, 5},
		// "250" echoes "25" (the two-digit field): erased, 99 typed.
		{"typed, field cut", "103d_steal_typed_cut.jsonl", `{"product":"equipment","count":250}`, 5},
		// 999 empty holds but 883 on dock: Enter would be refused, so
		// 883 is typed, which the two-digit field cuts to 99.
		{"max, short stock", "103d_steal_max_short_stock.jsonl", `{"product":"equipment","count":"max"}`, 5},
	} {
		if d := replay(t, c.capture, c.start, "steal", c.args); !d.OK {
			t.Errorf("%s: %+v", c.name, d)
		}
	}
}
