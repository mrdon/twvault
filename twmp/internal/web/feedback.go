package web

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/feedback"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// Feedback while testing: a box under the play page's terminal (and on
// the game's page) POSTs JSON to /games/{id}/feedback: the words, and
// the page's state (layout, skin, screen, the helper's View, whether the
// call is connected). The server adds what only it knows (who, which
// game, when, and the helper's recent events when the player has a live
// call on this game on this server), saves it (internal/feedback) and
// answers {"id": n} or {"error": "..."}. It works with or without a
// call: before dialling, after hanging up or being taken over, or with
// the socket dropped. Any signed-in player on a game they can see gets
// the box; the store limits how much each sends and keeps
// (internal/feedback).

// feedbackReadLimit caps a feedback request (the screen, a View, maybe
// a picture of the terminal).
const feedbackReadLimit = 2 << 20

// signedIn reports whether a player is signed in: who gets the box.
func signedIn(r *http.Request) bool {
	p := auth.From(r.Context())
	return p != nil && p.User != nil
}

// eventLog keeps the last events and Inputs of a call's helper, for
// feedback. Safe for the helper's reader and the socket at once.
type eventLog struct {
	mu   sync.Mutex
	recs []json.RawMessage
	next int
	full bool
}

// eventLogSize is how many records a feedback entry carries: enough to
// see what led up to it, without keeping a player's whole session.
const eventLogSize = 100

func (l *eventLog) add(kind string, data []byte) {
	if l == nil {
		return
	}
	var v any = string(data)
	if json.Valid(data) {
		v = json.RawMessage(append([]byte(nil), data...))
	}
	rec, err := json.Marshal(map[string]any{"t": time.Now().UTC().Format(time.RFC3339Nano), "kind": kind, "data": v})
	if err != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.recs) < eventLogSize {
		l.recs = append(l.recs, rec)
		return
	}
	l.recs[l.next] = rec
	l.next = (l.next + 1) % eventLogSize
	l.full = true
}

// snapshot is the records, oldest first.
func (l *eventLog) snapshot() []json.RawMessage {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]json.RawMessage, 0, len(l.recs))
	if l.full {
		out = append(out, l.recs[l.next:]...)
		return append(out, l.recs[:l.next]...)
	}
	return append(out, l.recs...)
}

// teeEvents copies each line of the event stream into log as the helper
// reads it.
func teeEvents(r io.Reader, l *eventLog) io.Reader {
	if l == nil {
		return r
	}
	pr, pw := io.Pipe()
	go func() {
		defer pw.Close()
		sc := bufio.NewScanner(io.TeeReader(r, pw))
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			if line := bytes.TrimSpace(sc.Bytes()); len(line) > 0 {
				l.add("event", line)
			}
		}
		// A line too long to keep: the helper still gets the rest.
		_, _ = io.Copy(pw, r)
	}()
	return pr
}

// postFeedback saves a signed-in player's feedback on a game (the route
// needs a user; CSRF is checked as for every POST).
func (s *Server) postFeedback(w http.ResponseWriter, r *http.Request) {
	reply := func(status int, v map[string]any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	id := r.PathValue("id")
	if !validID(id) {
		reply(http.StatusNotFound, map[string]any{"error": "No such game."})
		return
	}
	userID := auth.From(r.Context()).User.ID
	u, err := universes.Get(r.Context(), s.auth.Pool, id, userID)
	if err != nil || u.Role == "" && u.Visibility != universes.Public {
		reply(http.StatusNotFound, map[string]any{"error": "No such game."})
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, feedbackReadLimit))
	if err != nil {
		reply(http.StatusRequestEntityTooLarge, map[string]any{"error": "Too big to save."})
		return
	}
	live := s.calls.live(u.ID, userID)
	n, err := saveFeedback(r.Context(), &feedback.Store{Pool: s.auth.Pool, Unlimited: s.cfg.Dev}, userID, u.ID, live, s.calls.eventsOf(u.ID, userID), body)
	switch {
	case errors.Is(err, feedback.ErrDailyLimit), errors.Is(err, feedback.ErrMinuteLimit):
		reply(http.StatusTooManyRequests, map[string]any{"error": feedbackProblem(err)})
		return
	case err != nil:
		log.Error("twmp: saving feedback", "universe", u.ID, "err", err)
		reply(http.StatusBadRequest, map[string]any{"error": feedbackProblem(err)})
		return
	}
	reply(http.StatusOK, map[string]any{"id": n})
}

func feedbackProblem(err error) string {
	switch {
	case errors.Is(err, feedback.ErrEmpty):
		return "Type something first."
	case errors.Is(err, feedback.ErrTooBig):
		return "Too big to save."
	case errors.Is(err, feedback.ErrDailyLimit):
		return "That's plenty for today, thanks. Send more tomorrow."
	case errors.Is(err, feedback.ErrMinuteLimit):
		return "Thanks! Give it a minute before sending more."
	}
	return "Couldn't save it."
}

// saveFeedback stores one request's body: the page's fields go in state
// as they came, beside a "server" object of what the server knows.
// live says the player has a call on this game on this server; events
// is its helper's log, or nil (no call, or no helper on it).
func saveFeedback(ctx context.Context, store *feedback.Store, userID, universe string, live bool, events *eventLog, body []byte) (int64, error) {
	var page map[string]json.RawMessage
	if err := json.Unmarshal(body, &page); err != nil {
		return 0, err
	}
	str := func(k string) string {
		var s string
		_ = json.Unmarshal(page[k], &s)
		delete(page, k)
		return s
	}
	text := strings.TrimSpace(str("body"))
	layout, skin := str("layout"), str("skin")
	server, err := json.Marshal(map[string]any{
		"user_id":     userID,
		"universe_id": universe,
		"time":        time.Now().UTC().Format(time.RFC3339),
		"live_call":   live,
		"helper_on":   events != nil,
		"events":      events.snapshot(),
	})
	if err != nil {
		return 0, err
	}
	page["server"] = server
	state, err := json.Marshal(page)
	if err != nil {
		return 0, err
	}
	return store.Add(ctx, feedback.Entry{UserID: userID, UniverseID: universe,
		Layout: layout, Skin: skin, Body: text, State: state})
}

// panicFeedback files a panic the helper recovered from as feedback
// under the player whose game hit it, marked [auto], with its stack and
// the helper's recent events: the bug is triaged and fixed with the
// rest (the twmp-feedback skill), not left in a log nobody reads.
// The player's own daily limit applies, so a bug can't flood the table.
func panicFeedback(store *feedback.Store, userID, universe string, events *eventLog, where string, p any, stack []byte) {
	body := fmt.Sprintf("[auto] helper panic in %s: %v", where, p)
	state, err := json.Marshal(map[string]any{"auto": true, "server": map[string]any{
		"user_id":     userID,
		"universe_id": universe,
		"time":        time.Now().UTC().Format(time.RFC3339),
		"stack":       string(stack),
		"events":      events.snapshot(),
	}})
	if err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, err = store.Add(ctx, feedback.Entry{UserID: userID, UniverseID: universe,
			Body: body[:min(len(body), feedback.MaxBody)], State: state})
	}
	if err != nil {
		log.Error("twmp: filing a helper panic as feedback", "universe", universe, "err", err)
	}
}
