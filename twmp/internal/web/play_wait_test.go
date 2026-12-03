package web

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// Calling while someone else is on shows who and for how long, and
// offers an email when the line is free.
func TestPlayWaiting(t *testing.T) {
	st := newSite(t)
	ctx := context.Background()
	owner := st.browser(t)
	zed := uniqueHandle()
	st.signInByEmail(t, owner, uniqueEmail(), zed)
	f := newGameForm("Wait " + uniqueHandle())
	f.Set("visibility", "public")
	code, game, _ := owner.post("/games", f)
	if code != http.StatusSeeOther {
		t.Fatalf("create: %d", code)
	}
	id := strings.TrimPrefix(game, "/games/")
	st.waitReady(t, id)
	other := st.browser(t)
	st.signInByEmail(t, other, uniqueEmail(), uniqueHandle())
	if code, _, _ := other.post(game+"/join", nil); code != http.StatusSeeOther {
		t.Fatalf("join: %d", code)
	}

	// Refused as busy, but the line is free by the time the page loads.
	if _, _, body := other.get(game + "/play?busy=1"); !strings.Contains(body, msgBusyGone) {
		t.Error("no word that the line was busy a moment ago")
	}

	// Zed is on, for 12 minutes now.
	if _, err := st.svc.Pool.Exec(ctx, `INSERT INTO universe_turns (universe_id, user_id, token, taken_at, expires_at)
		SELECT $1, id, gen_random_uuid(), now() - interval '12 minutes', now() + interval '5 minutes'
		FROM users WHERE handle = $2`, id, zed); err != nil {
		t.Fatal(err)
	}
	code, _, body := other.get(game + "/play")
	if code != 200 || strings.Contains(body, "data-ws") || strings.Contains(body, "play.js") {
		t.Fatalf("waiting page: %d", code)
	}
	for _, want := range []string{zed + " is on. They've been on for 12 minutes.", "Email me when it's free", game + "/wait"} {
		if !strings.Contains(body, want) {
			t.Errorf("waiting page lacks %q", want)
		}
	}
	if code, loc, _ := other.post(game+"/wait", nil); code != http.StatusSeeOther || loc != game+"/play" {
		t.Fatalf("ask to wait: %d %s", code, loc)
	}
	_, _, body = other.get(game + "/play")
	if !strings.Contains(body, "We'll email you when it's free.") || strings.Contains(body, game+"/wait") {
		t.Error("asking isn't shown")
	}
	var asked bool
	if err := st.svc.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM universe_waiters WHERE universe_id = $1)`,
		id).Scan(&asked); err != nil || !asked {
		t.Errorf("not on the list: %v", err)
	}
	// Zed, in another window, is told so instead.
	if _, _, body := owner.get(game + "/play"); !strings.Contains(body, "already on this game in another window") {
		t.Error("the caller on the line got no word of it")
	}
	// Strangers can't put themselves on the list.
	stranger := st.browser(t)
	st.signInByEmail(t, stranger, uniqueEmail(), uniqueHandle())
	if code, _, _ := stranger.post(game+"/wait", nil); code != http.StatusForbidden {
		t.Errorf("a non-member asked to wait: %d", code)
	}
}

// The game's turns left reach the page as the game shows them.
func TestPlayTurnsLeft(t *testing.T) {
	st := newSite(t)
	owner, game := st.readyGame(t, "invite")
	c, _, err := owner.dial(game+"/play/ws", st.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	readFrame(t, c)
	st.sessions.session().turns <- 42
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	typ, data, err := c.Read(ctx)
	if err != nil || typ != websocket.MessageText || string(data) != "turns:42" {
		t.Fatalf("frame = %v %q %v", typ, data, err)
	}

	// My games shows the count the last call ended with.
	if _, _, body := owner.get("/games"); strings.Contains(body, "at your last call") {
		t.Error("turns left shown before any call ended")
	}
	if _, err := st.svc.Pool.Exec(context.Background(), `UPDATE universe_members SET turns_left = 37
		WHERE universe_id = $1`, strings.TrimPrefix(game, "/games/")); err != nil {
		t.Fatal(err)
	}
	if _, _, body := owner.get("/games"); !strings.Contains(body, `37 <span class="dim">at your last call</span>`) {
		t.Error("My games lacks the turns left")
	}
}
