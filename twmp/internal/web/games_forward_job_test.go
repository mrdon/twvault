package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/play"
)

// forwardSteps is a fast forward of a game with two rivals, up to its
// night (the fake holds it there until its gate opens).
var forwardSteps = []play.ForwardStep{
	{Kind: play.StepRivals, Rivals: []play.RivalOwed{{Name: "Krell Varn", Owed: 100}, {Name: "Madame Oro", Owed: 300}}},
	{Kind: play.StepRival, Rival: "Krell Varn", Owed: 100},
	{Kind: play.StepRival, Rival: "Krell Varn", Owed: 100, Used: 98, Done: true, Stopped: "out of turns"},
	{Kind: play.StepRival, Rival: "Madame Oro", Owed: 300},
	{Kind: play.StepRival, Rival: "Madame Oro", Owed: 300, Used: 120, Done: true, Stopped: "out of time"},
	{Kind: play.StepCalendar},
	{Kind: play.StepNight},
}

// forwardState reads the game's fast forward JSON as b.
func forwardState(t *testing.T, b *browser, loc string) (int, forwardJSON) {
	t.Helper()
	code, _, body := b.get(loc + "/forward")
	var j forwardJSON
	if code == http.StatusOK {
		if err := json.Unmarshal([]byte(body), &j); err != nil {
			t.Fatalf("%v: %s", err, body)
		}
	}
	return code, j
}

// waitForward waits for the game's fast forward to leave running.
func waitForward(t *testing.T, b *browser, loc string) forwardJSON {
	t.Helper()
	for range 200 {
		if _, j := forwardState(t, b, loc); j.State != "running" {
			return j
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the fast forward never ended")
	return forwardJSON{}
}

// Pressing Fast forward starts it in the background: the page shows
// its progress, live, instead of the button, reload or not; a second
// press is refused while it runs; when it ends the page says how, with
// the way back to Play.
func TestForwardProgress(t *testing.T) {
	st := newSite(t)
	owner, ownerHandle, loc := forwardGame(t, st)
	setPlayedToday(t, st, loc, ownerHandle)
	gate := make(chan struct{})
	st.sessions.mu.Lock()
	st.sessions.forwardSteps, st.sessions.forwardGate = forwardSteps, gate
	st.sessions.mu.Unlock()
	defer func() {
		select {
		case <-gate:
		default:
			close(gate)
		}
	}()

	if code, l, _ := owner.post(loc+"/forward", nil); code != http.StatusSeeOther || l != loc+"#forward" {
		t.Fatalf("fast forward: %d %s", code, l)
	}
	// It answers at the first step; the fake's others follow at once.
	var j forwardJSON
	for range 200 {
		if _, j = forwardState(t, owner, loc); len(j.Lines) == 4 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	var lines []string
	for _, l := range j.Lines {
		lines = append(lines, l.State+" "+l.Text)
	}
	want := []string{
		"done Krell Varn: 98 of 100 turns, out of turns",
		"done Madame Oro: 120 of 300 turns, out of time",
		"done Moving the calendar a day",
		"active Running the night (extern)",
	}
	if j.State != "running" || strings.Join(lines, "|") != strings.Join(want, "|") {
		t.Errorf("progress: %s %q", j.State, lines)
	}
	if l := j.Lines[0]; l.Value != 98 || l.Max != 100 || j.Lines[3].Max != 0 || j.Kind != "forward" {
		t.Errorf("bars: %+v: want a rival's turns used of owed, and none for the night", j)
	}
	for range 2 { // a reload shows the same
		_, _, body := owner.get(loc)
		if !strings.Contains(body, `data-forward="`+loc+`/forward"`) || !strings.Contains(body, "<progress max=") ||
			!strings.Contains(body, "Running the night (extern)") || strings.Contains(body, `action="`+loc+`/forward"`) {
			t.Fatal("the page doesn't show the fast forward's progress in place of the button")
		}
	}
	if code, _, _ := owner.post(loc+"/forward", nil); code != http.StatusConflict {
		t.Errorf("a second fast forward while one runs: %d", code)
	}

	close(gate)
	if j := waitForward(t, owner, loc); j.State != "done" ||
		j.Lines[len(j.Lines)-1].Text != "Done" {
		t.Errorf("after: %+v", j)
	}
	_, _, body := owner.get(loc)
	if strings.Contains(body, "data-forward=") || !strings.Contains(body, "in this game.") ||
		!strings.Contains(body, `href="`+loc+`/play"`) {
		t.Error("the page doesn't show the finished fast forward with the way back to Play")
	}
}

// A fast forward that fails says why and that the game is as it was.
func TestForwardFails(t *testing.T) {
	st := newSite(t)
	owner, ownerHandle, loc := forwardGame(t, st)
	setPlayedToday(t, st, loc, ownerHandle)
	st.sessions.mu.Lock()
	st.sessions.forwardSteps = forwardSteps[:3]
	st.sessions.forwardLate = errors.New("rival Krell Varn: the game crashed")
	st.sessions.mu.Unlock()
	if code, _, _ := owner.post(loc+"/forward", nil); code != http.StatusSeeOther {
		t.Fatalf("fast forward: %d", code)
	}
	if j := waitForward(t, owner, loc); j.State != "failed" {
		t.Fatalf("state %s", j.State)
	}
	_, _, body := owner.get(loc)
	if !strings.Contains(body, "Couldn&#39;t fast forward") || !strings.Contains(body, "Nothing changed: the game is as it was.") {
		t.Error("the page doesn't show the failure and the game's state")
	}
	if !strings.Contains(body, `action="`+loc+`/forward"`) {
		t.Error("no button to try again")
	}
}

// The job runs on its own: a request that gives up (a closed tab, a
// proxy's timeout) doesn't stop it.
func TestForwardOutlivesRequest(t *testing.T) {
	st := newSite(t)
	owner, ownerHandle, loc := forwardGame(t, st)
	setPlayedToday(t, st, loc, ownerHandle)
	gate := make(chan struct{})
	st.sessions.mu.Lock()
	st.sessions.forwardSteps, st.sessions.forwardGate = forwardSteps, gate
	st.sessions.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	var ownerID string
	if err := st.pool.QueryRow(ctx, `SELECT id FROM users WHERE handle = $1`, ownerHandle).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	began, err := st.srv.forwards.Start(ctx, st.sessions, strings.TrimPrefix(loc, "/games/"), ownerID)
	if err != nil {
		t.Fatal(err)
	}
	if err := <-began; err != nil {
		t.Fatal(err)
	}
	cancel()
	close(gate)
	if j := waitForward(t, owner, loc); j.State != "done" {
		t.Errorf("after the request gave up: %s", j.State)
	}
}

// Who may see a fast forward's progress: members; strangers get a 403
// (or a 404 for a private game), and a deleted game is a 404.
func TestForwardStatusAccess(t *testing.T) {
	st := newSite(t)
	owner, _, loc := forwardGame(t, st)
	if code, j := forwardState(t, owner, loc); code != http.StatusOK || j.State != "none" {
		t.Errorf("member before any: %d %s", code, j.State)
	}
	stranger := st.browser(t)
	st.signInByEmail(t, stranger, uniqueEmail(), uniqueHandle())
	if code, _ := forwardState(t, stranger, loc); code != http.StatusForbidden {
		t.Errorf("stranger: %d", code)
	}
	if code, _, _ := stranger.post(loc+"/forward", nil); code != http.StatusForbidden {
		t.Errorf("stranger's fast forward: %d", code)
	}
	if code, _, _ := owner.post(loc+"/delete", nil); code != http.StatusSeeOther {
		t.Fatalf("delete: %d", code)
	}
	if code, _ := forwardState(t, owner, loc); code != http.StatusNotFound {
		t.Errorf("deleted game's progress: %d", code)
	}
	if code, _, _ := owner.post(loc+"/forward", nil); code != http.StatusNotFound {
		t.Errorf("deleted game's fast forward: %d", code)
	}
}

// A fast forward the server stopped touching was cut off by a restart:
// the page says so, and that the game is as it was, and offers the
// button again.
func TestForwardStoppedByRestart(t *testing.T) {
	st := newSite(t)
	owner, ownerHandle, loc := forwardGame(t, st)
	setPlayedToday(t, st, loc, ownerHandle)
	gate := make(chan struct{})
	defer close(gate)
	st.sessions.mu.Lock()
	st.sessions.forwardSteps, st.sessions.forwardGate = forwardSteps[:2], gate
	st.sessions.mu.Unlock()
	if code, _, _ := owner.post(loc+"/forward", nil); code != http.StatusSeeOther {
		t.Fatalf("fast forward: %d", code)
	}
	for range 200 { // its last step written
		if _, j := forwardState(t, owner, loc); len(j.Lines) == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := st.pool.Exec(context.Background(), `UPDATE forward_jobs SET updated_at = now() - interval '5 minutes'
		WHERE universe_id = $1`, strings.TrimPrefix(loc, "/games/")); err != nil {
		t.Fatal(err)
	}
	_, _, body := owner.get(loc)
	if !strings.Contains(body, "The server restarted during the fast forward.") ||
		!strings.Contains(body, "Nothing changed: the game is as it was.") || strings.Contains(body, "data-forward=") {
		t.Error("the page doesn't show the stopped fast forward")
	}
	if !strings.Contains(body, `action="`+loc+`/forward"`) {
		t.Error("no button to try again")
	}
}
