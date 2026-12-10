package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/mrdon/twvault/twmp/internal/feedback"
)

// A client from outside the local network, as Dokku's nginx reports it.
const farClient = "203.0.113.9"

func (b *browser) getFrom(path, xff string) string {
	b.t.Helper()
	req, _ := http.NewRequest(http.MethodGet, b.base+path, nil)
	req.Header.Set("X-Forwarded-For", xff)
	resp, err := b.c.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return string(body)
}

func (b *browser) dialFrom(path, origin, xff string) (*websocket.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c := &http.Client{Jar: b.c.Jar, CheckRedirect: b.c.CheckRedirect}
	h := http.Header{"Origin": {origin}}
	if xff != "" {
		h.Set("X-Forwarded-For", xff)
	}
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(b.base, "http")+path,
		&websocket.DialOptions{HTTPClient: c, HTTPHeader: h})
	return conn, err
}

// postFeedback POSTs a feedback request as feedback.js does: JSON, the
// CSRF token in its header (csrf "" sends none), from xff ("" for none).
func (b *browser) postFeedback(path, words, csrf, xff string, extra map[string]any) (int, string) {
	b.t.Helper()
	m := map[string]any{"body": words, "layout": "classic", "skin": "bbs",
		"screen": map[string]any{"lines": []string{"Command [TL=00:00:00]:"}},
		"helper": map[string]any{"busy": false}, "connected": false}
	for k, v := range extra {
		m[k] = v
	}
	body, _ := json.Marshal(m)
	req, _ := http.NewRequest(http.MethodPost, b.base+path, strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	if xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	}
	resp, err := b.c.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(out)
}

type savedState struct {
	Connected bool
	Screen    struct{ Lines []string }
	Server    struct {
		UserID   string `json:"user_id"`
		LiveCall bool   `json:"live_call"`
		HelperOn bool   `json:"helper_on"`
	}
}

func savedFeedback(t *testing.T, st *site, reply string) (feedback.Entry, savedState) {
	t.Helper()
	var r struct {
		ID    int64
		Error string
	}
	if err := json.Unmarshal([]byte(reply), &r); err != nil || r.ID == 0 {
		t.Fatalf("answer = %q", reply)
	}
	e, err := (&feedback.Store{Pool: st.svc.Pool}).Get(context.Background(), r.ID)
	if err != nil {
		t.Fatal(err)
	}
	var state savedState
	if err := json.Unmarshal(e.State, &state); err != nil {
		t.Fatal(err)
	}
	return e, state
}

// With no call at all (before dialling, after hanging up or a
// takeover), a local tester's feedback saves what the page sent.
func TestFeedbackWithNoCallIsSaved(t *testing.T) {
	st := newSite(t)
	owner, game := st.readyGame(t, "invite")
	for _, path := range []string{game + "/play", game} {
		if _, _, body := owner.get(path); !strings.Contains(body, `id="feedback"`) || !strings.Contains(body, game+"/feedback") {
			t.Fatalf("no feedback box on %s for a local client", path)
		}
	}
	words := "the pairs list is cut off " + uniqueHandle()
	// A picture of the terminal makes it bigger than any form.
	code, reply := owner.postFeedback(game+"/feedback", words, owner.csrf(), "", map[string]any{"picture": strings.Repeat("x", 200_000)})
	if code != http.StatusOK {
		t.Fatalf("code %d: %s", code, reply)
	}
	e, state := savedFeedback(t, st, reply)
	if e.Body != words || e.Layout != "classic" || e.Skin != "bbs" || e.UniverseID != strings.TrimPrefix(game, "/games/") {
		t.Fatalf("entry = %+v", e)
	}
	if len(state.Screen.Lines) != 1 || state.Connected || state.Server.UserID != e.UserID || state.Server.LiveCall || state.Server.HelperOn {
		t.Fatalf("state = %s", e.State)
	}
	// Empty words are refused, with a reason.
	if code, reply := owner.postFeedback(game+"/feedback", "  ", owner.csrf(), "", nil); code != http.StatusBadRequest || !strings.Contains(reply, "Type something") {
		t.Fatalf("empty: %d %q", code, reply)
	}
}

// During a call the server notes it, and would attach its helper's
// recent events (the fake session runs no helper).
func TestFeedbackDuringCallNotesTheCall(t *testing.T) {
	st := newSite(t)
	owner, game := st.readyGame(t, "invite")
	c, err := owner.dialFrom(game+"/play/ws", st.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	readFrame(t, c)
	code, reply := owner.postFeedback(game+"/feedback", "mid-call "+uniqueHandle(), owner.csrf(), "", map[string]any{"connected": true})
	if code != http.StatusOK {
		t.Fatalf("code %d: %s", code, reply)
	}
	if _, state := savedFeedback(t, st, reply); !state.Connected || !state.Server.LiveCall || state.Server.HelperOn {
		t.Fatalf("state = %+v", state)
	}
}

// Anyone signed in gets the box and is heard, from anywhere: here a
// client from the internet, as Dokku's nginx reports it.
func TestFeedbackFromAnySignedInPlayer(t *testing.T) {
	st := newSite(t)
	owner, game := st.readyGame(t, "invite")
	for _, path := range []string{game + "/play", game} {
		if body := owner.getFrom(path, farClient); !strings.Contains(body, `id="feedback"`) {
			t.Fatalf("no feedback box on %s for a far client", path)
		}
	}
	code, reply := owner.postFeedback(game+"/feedback", "from afar "+uniqueHandle(), owner.csrf(), farClient, nil)
	if code != http.StatusOK {
		t.Fatalf("far client: %d %s", code, reply)
	}
	savedFeedback(t, st, reply)
}

// Signed out, or without the CSRF token: refused, nothing saved.
func TestFeedbackRefused(t *testing.T) {
	st := newSite(t)
	owner, game := st.readyGame(t, "public")
	stranger := st.browser(t)
	words := "sneaky " + uniqueHandle()
	if code, reply := stranger.postFeedback(game+"/feedback", words, stranger.csrf(), "", nil); code == http.StatusOK {
		t.Fatalf("signed out: code %d: %s", code, reply)
	}
	for _, tc := range []struct{ name, csrf string }{{"no csrf", ""}, {"forged csrf", "forged"}} {
		if code, reply := owner.postFeedback(game+"/feedback", words, tc.csrf, "", nil); code != http.StatusForbidden {
			t.Fatalf("%s: code %d: %s", tc.name, code, reply)
		}
	}
	var n int
	if err := st.svc.Pool.QueryRow(context.Background(), `SELECT count(*) FROM helper_feedback WHERE body = $1`, words).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("refused feedback saved %d times", n)
	}
}

// At most feedback.PerMinute a minute and feedback.PerDay a day, each
// counted from the table.
func TestFeedbackRateLimited(t *testing.T) {
	st := newSite(t)
	owner, game := st.readyGame(t, "invite")
	var userID string
	for i := range feedback.PerMinute {
		code, reply := owner.postFeedback(game+"/feedback", fmt.Sprintf("note %d", i), owner.csrf(), "", nil)
		if code != http.StatusOK {
			t.Fatalf("send %d: %d %s", i, code, reply)
		}
		e, _ := savedFeedback(t, st, reply)
		userID = e.UserID
	}
	code, reply := owner.postFeedback(game+"/feedback", "one more", owner.csrf(), "", nil)
	if code != http.StatusTooManyRequests || !strings.Contains(reply, "minute") {
		t.Fatalf("over the minute: %d %s", code, reply)
	}
	// Out of the minute but within the day: the day's cap.
	ctx := context.Background()
	if _, err := st.svc.Pool.Exec(ctx, `UPDATE helper_feedback SET created_at = now() - interval '1 hour' WHERE user_id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.svc.Pool.Exec(ctx, `INSERT INTO helper_feedback (user_id, body, created_at)
		SELECT $1, 'earlier', now() - interval '2 hours' FROM generate_series(1, $2)`, userID, feedback.PerDay-feedback.PerMinute-1); err != nil {
		t.Fatal(err)
	}
	if code, reply := owner.postFeedback(game+"/feedback", "the tenth", owner.csrf(), "", nil); code != http.StatusOK {
		t.Fatalf("tenth: %d %s", code, reply)
	}
	code, reply = owner.postFeedback(game+"/feedback", "the eleventh", owner.csrf(), "", nil)
	if code != http.StatusTooManyRequests || !strings.Contains(reply, "plenty for today") {
		t.Fatalf("over the day: %d %s", code, reply)
	}
}

// Writing prunes: entries handled over a month ago, and a player's
// oldest past feedback.KeepPer. Nothing else runs to do it.
func TestFeedbackPrunedOnInsert(t *testing.T) {
	st := newSite(t)
	owner, game := st.readyGame(t, "invite")
	_, reply := owner.postFeedback(game+"/feedback", "first", owner.csrf(), "", nil)
	first, _ := savedFeedback(t, st, reply)
	ctx, db := context.Background(), st.svc.Pool
	// Old enough not to count against the rate limit.
	if _, err := db.Exec(ctx, `INSERT INTO helper_feedback (user_id, body, created_at)
		SELECT $1, 'old ' || n, now() - interval '2 days' FROM generate_series(1, $2) n`, first.UserID, feedback.KeepPer+5); err != nil {
		t.Fatal(err)
	}
	var stale, recent int64
	for _, x := range []struct {
		id  *int64
		ago string
	}{{&stale, "31 days"}, {&recent, "1 day"}} {
		if err := db.QueryRow(ctx, `INSERT INTO helper_feedback (user_id, body, created_at, handled_at)
			VALUES ($1, 'handled', now() - interval '40 days', now() - $2::interval) RETURNING id`, first.UserID, x.ago).Scan(x.id); err != nil {
			t.Fatal(err)
		}
	}
	if code, reply := owner.postFeedback(game+"/feedback", "latest", owner.csrf(), "", nil); code != http.StatusOK {
		t.Fatalf("latest: %d %s", code, reply)
	}
	var n int
	var hasFirst, hasStale, hasRecent bool
	if err := db.QueryRow(ctx, `SELECT count(*), bool_or(id = $2), bool_or(id = $3), bool_or(id = $4)
		FROM helper_feedback WHERE user_id = $1`, first.UserID, first.ID, stale, recent).Scan(&n, &hasFirst, &hasStale, &hasRecent); err != nil {
		t.Fatal(err)
	}
	if n != feedback.KeepPer || hasFirst || hasStale || !hasRecent {
		t.Fatalf("kept %d, first %v, stale handled %v, recent handled %v", n, hasFirst, hasStale, hasRecent)
	}
}

func TestEventLogKeepsTheLast(t *testing.T) {
	if eventLogSize != 100 {
		t.Fatalf("a feedback entry carries %d events, want the last 100", eventLogSize)
	}
	l := &eventLog{}
	r := teeEvents(strings.NewReader(func() string {
		var b strings.Builder
		for i := range eventLogSize + 5 {
			fmt.Fprintf(&b, "{\"n\":%d}\n", i)
		}
		return b.String()
	}()), l)
	if _, err := io.Copy(io.Discard, r); err != nil {
		t.Fatal(err)
	}
	l.add("input", []byte(`{"run":"explore"}`))
	got := l.snapshot()
	if len(got) != eventLogSize {
		t.Fatalf("kept %d", len(got))
	}
	if !strings.Contains(string(got[0]), `"n":6`) || !strings.Contains(string(got[len(got)-1]), `"kind":"input"`) {
		t.Fatalf("first %s, last %s", got[0], got[len(got)-1])
	}
}

// A panic the helper recovered from is filed as feedback under the
// player, marked [auto], with its stack, for the triage to pick up.
func TestHelperPanicIsFiled(t *testing.T) {
	st := newSite(t)
	owner, game := st.readyGame(t, "invite")
	_, reply := owner.postFeedback(game+"/feedback", "hi "+uniqueHandle(), owner.csrf(), "", nil)
	first, _ := savedFeedback(t, st, reply)
	store := &feedback.Store{Pool: st.svc.Pool}
	panicFeedback(store, first.UserID, first.UniverseID, &eventLog{}, "event", "slice bounds", []byte("goroutine 1 [running]"))
	list, err := store.List(context.Background(), 500)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range list {
		if e.UserID == first.UserID && e.ID != first.ID {
			if e, err = store.Get(context.Background(), e.ID); err != nil { // List leaves out state
				t.Fatal(err)
			}
			var state struct {
				Auto   bool
				Server struct{ Stack string }
			}
			if json.Unmarshal(e.State, &state) != nil || !state.Auto || state.Server.Stack != "goroutine 1 [running]" ||
				e.Body != "[auto] helper panic in event: slice bounds" || e.UniverseID != first.UniverseID {
				t.Fatalf("entry %+v %s", e, e.State)
			}
			return
		}
	}
	t.Fatal("no entry filed")
}
