package web

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/play"
)

const (
	forwardButton = "Fast forward 24 hours"
	forwardOff    = `type="button" disabled>Fast forward 24 hours`
	forwardForm   = `/forward">`
)

// forwardGame makes a public game for a new signed-in owner, returning
// the owner, their handle and the game's page.
func forwardGame(t *testing.T, st *site) (*browser, string, string) {
	t.Helper()
	owner, handle := st.browser(t), uniqueHandle()
	st.signInByEmail(t, owner, uniqueEmail(), handle)
	f := newGameForm("Solo " + uniqueHandle())
	f.Set("visibility", "public")
	_, loc, _ := owner.post("/games", f)
	st.waitReady(t, strings.TrimPrefix(loc, "/games/"))
	return owner, handle, loc
}

// setPlayedToday records that the member with handle who played on the
// game's date today.
func setPlayedToday(t *testing.T, st *site, loc, who string) {
	t.Helper()
	now := time.Now()
	if _, err := st.svc.Pool.Exec(context.Background(), `UPDATE universe_members m SET out_day = $3
		FROM users u WHERE u.id = m.user_id AND m.universe_id = $1 AND u.handle = $2`,
		strings.TrimPrefix(loc, "/games/"), who,
		time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
}

// Members see the fast forward button; it's grayed out, naming who it
// waits for, until every member has played today, whatever their turns.
// Pressing it asks the game server, as that member. (turns tests what
// the server does.)
func TestForwardButton(t *testing.T) {
	st := newSite(t)
	owner, ownerHandle, loc := forwardGame(t, st)
	page := func(b *browser) string {
		t.Helper()
		_, _, body := b.get(loc)
		return body
	}

	if body := page(owner); !strings.Contains(body, forwardOff) || !strings.Contains(body, "waits for "+ownerHandle+" to play today") {
		t.Error("before playing: not grayed out, naming the owner")
	}
	setPlayedToday(t, st, loc, ownerHandle)
	if body := page(owner); !strings.Contains(body, forwardForm) || strings.Contains(body, forwardOff) {
		t.Fatal("solo player who has played today can't fast forward")
	}

	// A second player who hasn't played holds it back, for both.
	player, playerHandle := st.browser(t), uniqueHandle()
	st.signInByEmail(t, player, uniqueEmail(), playerHandle)
	player.post(loc+"/join", nil)
	for _, b := range []*browser{owner, player} {
		if body := page(b); !strings.Contains(body, forwardOff) || !strings.Contains(body, "waits for "+playerHandle+" to play") {
			t.Error("not grayed out while a player hasn't played")
		}
	}
	setPlayedToday(t, st, loc, playerHandle)
	if !strings.Contains(page(player), forwardForm) {
		t.Error("everyone played: not offered")
	}

	// Strangers can't; members can.
	stranger := st.browser(t)
	st.signInByEmail(t, stranger, uniqueEmail(), uniqueHandle())
	if strings.Contains(page(stranger), forwardButton) {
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

	// What the game server refuses: someone on the game, someone who
	// hasn't played, a member who has just left, a game just deleted.
	for _, c := range []struct {
		err  error
		code int
	}{
		{play.ErrBusy, http.StatusConflict},
		{play.ErrNoForward, http.StatusConflict},
		{play.ErrNotMember, http.StatusForbidden},
		{play.ErrNotFound, http.StatusNotFound},
	} {
		st.sessions.mu.Lock()
		st.sessions.forwardErr = c.err
		st.sessions.mu.Unlock()
		if code, _, _ := owner.post(loc+"/forward", nil); code != c.code {
			t.Errorf("%v: %d, want %d", c.err, code, c.code)
		}
	}
}

// The game's creator, its sysop, can turn fast forward off on the Edit
// page, or when making the game: then no button, and the form is
// refused. Only the creator can change it.
func TestForwardGameSetting(t *testing.T) {
	st := newSite(t)
	owner, ownerHandle, loc := forwardGame(t, st)
	setPlayedToday(t, st, loc, ownerHandle)
	player := st.browser(t)
	st.signInByEmail(t, player, uniqueEmail(), uniqueHandle())
	player.post(loc+"/join", nil)
	const on = `name="allow_forward" value="1" checked`

	if _, _, body := owner.get(loc + "/edit"); !strings.Contains(body, on) {
		t.Fatal("edit page doesn't show fast forward on")
	}
	if code, _, _ := player.post(loc+"/forwarding", nil); code != http.StatusForbidden {
		t.Errorf("a player turned it off: %d", code)
	}
	if code, l, _ := owner.post(loc+"/forwarding", nil); code != http.StatusSeeOther || !strings.Contains(l, "/edit?ok=forwarding") {
		t.Fatalf("turn off: %d %s", code, l)
	}
	for _, b := range []*browser{owner, player} {
		if _, _, body := b.get(loc); strings.Contains(body, forwardButton) {
			t.Error("button shown while the creator has it off")
		}
	}
	if code, _, _ := owner.post(loc+"/forward", nil); code != http.StatusNotFound {
		t.Errorf("fast forward while off: %d", code)
	}
	if code, _, _ := owner.post(loc+"/forwarding", map[string][]string{"allow_forward": {"1"}}); code != http.StatusSeeOther {
		t.Fatalf("turn on: %d", code)
	}
	if _, _, body := player.get(loc); !strings.Contains(body, forwardButton) {
		t.Error("button gone after the creator turned it back on")
	}

	// Made with it off; the form starts with it on.
	f := newGameForm("Real time " + uniqueHandle())
	f.Del("allow_forward")
	_, loc2, _ := owner.post("/games", f)
	st.waitReady(t, strings.TrimPrefix(loc2, "/games/"))
	if _, _, body := owner.get(loc2); strings.Contains(body, forwardButton) {
		t.Error("a game made with fast forward off shows the button")
	}
	if _, _, body := owner.get("/games/new"); !strings.Contains(body, on) {
		t.Error("the new game form doesn't start with fast forward on")
	}
}
