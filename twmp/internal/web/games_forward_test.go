package web

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

const forwardButton = "Fast forward 24 hours"

// The game page offers a fast forward to members of a classic, midnight
// game once every player is out of turns today; pressing it asks the
// game server, as that member. (turns tests what the server does.)
func TestForwardButton(t *testing.T) {
	st := newSite(t)
	ctx := context.Background()
	owner, ownerHandle := st.browser(t), uniqueHandle()
	st.signInByEmail(t, owner, uniqueEmail(), ownerHandle)
	f := newGameForm("Solo " + uniqueHandle())
	f.Set("visibility", "public")
	f.Set("day_ends", "midnight")
	_, loc, _ := owner.post("/games", f)
	id := strings.TrimPrefix(loc, "/games/")
	st.waitReady(t, id)
	out := func(who string) {
		t.Helper()
		now := time.Now()
		if _, err := st.svc.Pool.Exec(ctx, `UPDATE universe_members m SET out_day = $3
			FROM users u WHERE u.id = m.user_id AND m.universe_id = $1 AND u.handle = $2`, id, who,
			time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
	}
	shown := func(b *browser) bool {
		t.Helper()
		_, _, body := b.get(loc)
		return strings.Contains(body, forwardButton)
	}

	if shown(owner) {
		t.Error("offered with turns left")
	}
	out(ownerHandle)
	if !shown(owner) {
		t.Fatal("solo player out of turns isn't offered a fast forward")
	}

	// A second player with turns holds it back, for both.
	player, playerHandle := st.browser(t), uniqueHandle()
	st.signInByEmail(t, player, uniqueEmail(), playerHandle)
	player.post(loc+"/join", nil)
	if shown(owner) || shown(player) {
		t.Error("offered while a player has turns")
	}
	out(playerHandle)
	if !shown(player) {
		t.Error("everyone out: not offered")
	}

	// Strangers can't; members can.
	stranger := st.browser(t)
	st.signInByEmail(t, stranger, uniqueEmail(), uniqueHandle())
	if shown(stranger) {
		t.Error("a stranger is offered a fast forward")
	}
	if code, _, _ := stranger.post(loc+"/forward", nil); code != http.StatusForbidden {
		t.Errorf("a stranger's fast forward: %d", code)
	}
	if code, l, _ := player.post(loc+"/forward", nil); code != http.StatusSeeOther || !strings.Contains(l, "ok=forward") {
		t.Errorf("fast forward: %d %s", code, l)
	}
	st.sessions.mu.Lock()
	n := len(st.sessions.forwards)
	st.sessions.mu.Unlock()
	if n != 1 {
		t.Errorf("the game server was asked %d times", n)
	}

	// Someone on the game: refused.
	st.sessions.mu.Lock()
	st.sessions.busy = true
	st.sessions.mu.Unlock()
	if code, _, _ := owner.post(loc+"/forward", nil); code != http.StatusConflict {
		t.Errorf("busy game: %d", code)
	}

	// A game whose day ends when everyone's done turns it by itself.
	if _, err := st.svc.Pool.Exec(ctx, `UPDATE universes SET day_ends = 'all_done' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	st.sessions.mu.Lock()
	st.sessions.busy = false
	st.sessions.mu.Unlock()
	if shown(owner) {
		t.Error("offered in an all-done game")
	}
}
