package replays

import "testing"

// The texts are tag.go's, as testdata/tags.want has them.
func TestTold(t *testing.T) {
	for _, c := range []struct{ kind, text, want string }{
		{KindFed, "The Federation shot down your fighters in sector 1", "Zed's fighters were shot down by the Federation in sector 1"},
		{KindDeath, "Your ship was destroyed by Tester2; escaped in a pod to sector 450", "Zed's ship was destroyed by Tester2, escaping in a pod to sector 450"},
		{KindDeath, "Your ship was destroyed by Asgard", "Zed's ship was destroyed by Asgard"},
		{KindAmbush, "Alice's fighters attacked your ship in sector 1000: 328 fighters lost", "Alice's fighters attacked Zed's ship in sector 1000: 328 fighters lost"},
		{KindKill, "Destroyed Tester's ship", "Zed destroyed Tester's ship"},
		{KindMines, "Hit 5 mines in sector 1000", "Zed hit 5 mines in sector 1000"},
		{KindBusted, "Busted at a port", "Zed was busted at a port"},
		{KindRank, "Now a Lieutenant (was a Private)", "Zed is now a Lieutenant (was a Private)"},
		{KindReward, "Collected a 23,500 credit reward for BOB", "Zed collected a 23,500 credit reward for BOB"},
		{KindClip, "Clip from your turn, 0:01 to 0:05", "Clip from Zed's turn, 0:01 to 0:05"},
		{KindClip, "my best run", "my best run"},
	} {
		if got := Told(c.kind, c.text, "Zed"); got != c.want {
			t.Errorf("Told(%s, %q) = %q, want %q", c.kind, c.text, got, c.want)
		}
	}
	h := &Highlight{UserID: "u1", Kind: KindFed, Text: "The Federation shot down your fighters", Player: "Zed"}
	if got := h.TextFor("u1"); got != h.Text {
		t.Errorf("own player reads %q", got)
	}
	if got := h.TextFor(""); got != "Zed's fighters were shot down by the Federation" {
		t.Errorf("signed out reads %q", got)
	}
}
