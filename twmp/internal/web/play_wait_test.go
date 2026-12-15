package web

import (
	"context"
	"net/http"
	"net/url"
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
	if !strings.Contains(body, "We'll email you when it's free.") || !strings.Contains(body, `name="cancel"`) ||
		strings.Contains(body, "Email me when it's free") {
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
	// Once that call has hung up and only its saving runs (the rivals'
	// moves), zed sees that instead, with its log.
	if _, err := st.svc.Pool.Exec(ctx, `INSERT INTO forward_jobs (universe_id, user_id, kind, state, progress)
		SELECT $1, id, 'call', 'running', '{"lines": [{"text": "Baron Bob: playing, 90 turns owed", "state": "active", "max": 90, "value": 40}]}'
		FROM users WHERE handle = $2`, id, zed); err != nil {
		t.Fatal(err)
	}
	if _, _, body := owner.get(game + "/play"); !strings.Contains(body, "Your last call is still saving") ||
		!strings.Contains(body, "Baron Bob: playing, 90 turns owed") || !strings.Contains(body, "data-forward=") ||
		strings.Contains(body, msgSelfOn) || strings.Contains(body, "data-ws") {
		t.Errorf("a call still saving:\n%s", body)
	}
	if _, err := st.svc.Pool.Exec(ctx, `DELETE FROM forward_jobs WHERE universe_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	// Nor does the game page offer zed the email.
	if _, _, body := owner.get(game); strings.Contains(body, "Email me when it's free") {
		t.Error("the caller on the line was offered an email about their own call")
	}
	// Asking about one's own call does nothing.
	if code, _, _ := owner.post(game+"/wait", nil); code != http.StatusSeeOther {
		t.Fatalf("ask own call: %d", code)
	}
	var zedAsked bool
	if err := st.svc.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM universe_waiters w JOIN users u ON u.id = w.user_id
		WHERE w.universe_id = $1 AND u.handle = $2)`, id, zed).Scan(&zedAsked); err != nil || zedAsked {
		t.Errorf("zed waits for zed: %v", err)
	}

	// The game page shows the ask too, and cancels it, back to itself.
	_, _, body = other.get(game)
	if !strings.Contains(body, zed+" is playing.") || !strings.Contains(body, "We'll email you when it's free.") {
		t.Error("the game page doesn't show the ask")
	}
	cancel := url.Values{"cancel": {"1"}, "back": {"game"}}
	if code, loc, _ := other.post(game+"/wait", cancel); code != http.StatusSeeOther || loc != game {
		t.Fatalf("cancel: %d %s", code, loc)
	}
	_, _, body = other.get(game)
	if !strings.Contains(body, "Email me when it's free") || strings.Contains(body, "We'll email you") {
		t.Error("the game page doesn't offer the email after cancelling")
	}
	if code, loc, _ := other.post(game+"/wait", url.Values{"back": {"game"}}); code != http.StatusSeeOther || loc != game {
		t.Fatalf("ask from the game page: %d %s", code, loc)
	}
	if _, _, body = other.get(game); !strings.Contains(body, "We'll email you when it's free.") {
		t.Error("asking from the game page isn't shown")
	}

	// Strangers can't put themselves on the list.
	stranger := st.browser(t)
	st.signInByEmail(t, stranger, uniqueEmail(), uniqueHandle())
	if code, _, _ := stranger.post(game+"/wait", nil); code != http.StatusForbidden {
		t.Errorf("a non-member asked to wait: %d", code)
	}
	// Nor find a private game that way.
	if _, err := st.svc.Pool.Exec(ctx, `UPDATE universes SET visibility = 'invite' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := stranger.post(game+"/wait", nil); code != http.StatusNotFound {
		t.Errorf("a stranger asked to wait on a private game: %d", code)
	}

	// Once zed is off, asking does nothing: the game is free to play.
	if _, err := st.svc.Pool.Exec(ctx, `DELETE FROM universe_turns WHERE universe_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := other.post(game+"/wait", cancel); code != http.StatusSeeOther {
		t.Fatal(code)
	}
	if code, _, _ := other.post(game+"/wait", nil); code != http.StatusSeeOther {
		t.Fatal(code)
	}
	if err := st.svc.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM universe_waiters WHERE universe_id = $1)`,
		id).Scan(&asked); err != nil || asked {
		t.Errorf("asked about a free game: %v", err)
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
