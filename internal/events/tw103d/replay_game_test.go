package tw103d

import "testing"

// game_status (V) on a registered game that shows where the StarDock
// is.
func TestReplayGameStatus(t *testing.T) {
	d := replay(t, "103d_game_status.jsonl", 5, "game_status", `{}`)
	if !d.OK {
		t.Errorf("game_status: %+v", d)
	}
}
