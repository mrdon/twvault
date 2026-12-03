package turns

import (
	"os"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/play"
)

// Event streams captured from real 1.03d sessions (replays' testdata),
// written in odd-sized pieces as a live stream may arrive.
func TestEnding(t *testing.T) {
	for _, c := range []struct {
		file string
		want play.Ending
	}{
		// A normal session: the last turns shown.
		{"103d_trades", play.Ending{TurnsLeft: 35, HasTurns: true}},
		// Destroyed at the end: the game threw the player out.
		{"103d_port_crimes", play.Ending{TurnsLeft: 4997, HasTurns: true, Destroyed: true}},
		// Destroyed while away (mail at login), then still playing.
		{"103d_destroyed_mail", play.Ending{TurnsLeft: 0, HasTurns: true}},
	} {
		b, err := os.ReadFile("../replays/testdata/" + c.file + ".events.jsonl")
		if err != nil {
			t.Fatal(err)
		}
		var e ending
		for len(b) > 0 {
			n := min(len(b), 37)
			e.Write(b[:n])
			b = b[n:]
		}
		if got := e.get(); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.file, got, c.want)
		}
	}
}
