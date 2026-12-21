package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"runtime/debug"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/play"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// The built-in helper runs beside a call as a client of the session
// (play.Streamer): it reads the turn's event stream and writes to its
// input channel, and the page only draws its views. Text frames carry
// it both ways: "assist:" then a View's JSON to the page, "assist:" then
// an Input's JSON from it.
const msgAssist = "assist:"

// helperSaveGrace is how long a call that has ended waits for its helper
// to save the player's notebook.
const helperSaveGrace = 30 * time.Second

// startHelper runs the helper for a session that offers its stream.
// The notebook is the helper's own, a client's data kept by the web app
// (Notebooks), not by the game session. It returns the handler for the
// page's helper frames and a wait for the helper to finish (nil and a
// no-op when the session has no stream). events, if not nil, keeps the
// helper's recent events and Inputs for feedback (feedback.go). typed
// tells the helper the player typed into the game (assist.Input.Typed).
func startHelper(ctx context.Context, conn *websocket.Conn, sess play.Session, notebook assist.Store, opts func() assist.Options, universe string, events *eventLog) (handle func(string) bool, typed func([]byte), wait func()) {
	st, ok := sess.(play.Streamer)
	if !ok || notebook == nil {
		return nil, nil, func() {}
	}
	stream, send, ok := st.Stream()
	if !ok {
		return nil, nil, func() {}
	}
	stream = teeEvents(stream, events)
	// The page lists what happened (play_events.go). A page gone is the
	// call's business: the write fails and the helper carries on.
	stream = teePage(stream, func(b []byte) { _ = conn.Write(ctx, websocket.MessageText, b) })
	// Only now, with the helper starting: options read (and decrypt)
	// the player's model key.
	o := opts()
	inputs := make(chan assist.Input, 8)
	var lastShown string
	show := func(v assist.View) {
		if log.Enabled() {
			// What the player sees change: how errands end and start.
			shown := fmt.Sprintf("ready=%v running=%v note=%q kind=%s", v.Ready, v.Running != nil, v.Note, v.NoteKind)
			if shown != lastShown {
				lastShown = shown
				log.Debug("twmp: helper view", "view", shown)
			}
		}
		b, err := json.Marshal(v)
		if err != nil {
			return
		}
		// A page gone is the call's business, not the helper's: it
		// carries on to the end of the stream and saves its notebook.
		_ = conn.Write(ctx, websocket.MessageText, append([]byte(msgAssist), b...))
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		// A helper bug ends the helper, not the server and every game on
		// it. The game goes on without it, so its stream is drained.
		defer func() {
			if p := recover(); p != nil {
				stack := debug.Stack()
				log.Error("twmp: helper panic", "universe", universe, "panic", p, "stack", string(stack))
				if o.OnPanic != nil {
					o.OnPanic("helper", p, stack)
				}
				// Not here: done must close now, or each key typed
				// waits on a helper that is gone.
				go func() { _, _ = io.Copy(io.Discard, stream) }()
			}
		}()
		// Not ctx's end: the helper ends with the stream, at the end of
		// the turn, and must save after the page has gone.
		err := assist.RunWith(context.WithoutCancel(ctx), assist.Link{Events: stream, Send: send}, notebook, show, inputs, o)
		if err != nil {
			log.Error("twmp: helper", "universe", universe, "err", err)
		}
	}()
	typed = func(keys []byte) {
		// Not dropped when the helper is behind: it tracks what is typed
		// and unsent at the prompt from these keys (assist/typing.go).
		// Bounded, so a stuck helper can't hold the player's keys up.
		select {
		case inputs <- assist.Input{Typed: true, Keys: string(keys)}:
		case <-done:
		case <-time.After(time.Second):
		}
	}
	handle = func(msg string) bool {
		body, ok := strings.CutPrefix(msg, msgAssist)
		if !ok {
			return false
		}
		events.add("input", []byte(body))
		log.Debug("twmp: helper input", "input", body)
		var in assist.Input
		if json.Unmarshal([]byte(body), &in) == nil {
			select {
			case inputs <- in:
			default: // a page sending faster than anyone types
			}
		}
		return true
	}
	wait = func() {
		select {
		case <-done:
		case <-time.After(helperSaveGrace):
			log.Warn("twmp: helper didn't finish after the call", "universe", universe)
		}
	}
	return handle, typed, wait
}

// Notebooks keeps each player's helper notebook per game.
type Notebooks interface {
	For(universeID, userID string) assist.Store
}

// SetNotebooks turns the built-in helper on: without a place for its
// notebooks it is off.
func (s *Server) SetNotebooks(n Notebooks) { s.notebooks = n }

// notebookFor is the player's notebook in the game, or nil, which keeps
// the built-in helper off, when the game's creator doesn't allow it.
func (s *Server) notebookFor(u *universes.Universe, userID string) assist.Store {
	if s.notebooks == nil || !u.AllowAssist {
		return nil
	}
	return s.notebooks.For(u.ID, userID)
}
