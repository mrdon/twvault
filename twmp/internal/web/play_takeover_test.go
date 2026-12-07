package web

import (
	"context"
	"strings"
	"testing"
)

// QA D10: reloading the play page takes the player's own call over at
// once: the page shows the terminal, not "already on this game in
// another window"; the old socket closes saying why, its game hangs up
// (and saves), and the new call gets the game.
func TestPlayTakeover(t *testing.T) {
	st := newSite(t)
	owner, game := st.readyGame(t, "invite")
	st.sessions.mu.Lock()
	st.sessions.one = true
	st.sessions.mu.Unlock()
	old, _, err := owner.dial(game+"/play/ws", st.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer old.CloseNow()
	readFrame(t, old)
	first := st.sessions.session()

	// The lease, as the real game service holds it.
	id := strings.TrimPrefix(game, "/games/")
	if _, err := st.svc.Pool.Exec(context.Background(), `INSERT INTO universe_turns (universe_id, user_id, token, expires_at)
		SELECT universe_id, user_id, gen_random_uuid(), now() + interval '5 minutes'
		FROM universe_members WHERE universe_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, _, body := owner.get(game + "/play"); strings.Contains(body, msgSelfOn) || !strings.Contains(body, "data-ws") {
		t.Fatal("a reload was told it is on in another window")
	}

	c, _, err := owner.dial(game+"/play/ws", st.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	closedWith(t, old, closeTakenOver, msgTakenOver)
	if got := readFrame(t, c); got != greeting {
		t.Fatalf("new call got %q", got)
	}
	if st.sessions.session() == first {
		t.Fatal("no new session")
	}
	first.mu.Lock()
	n := first.hangups
	first.mu.Unlock()
	if n != 1 {
		t.Fatalf("old game hung up %d times", n)
	}
}
