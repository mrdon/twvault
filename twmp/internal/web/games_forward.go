package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/forwards"
	"github.com/mrdon/twvault/twmp/internal/play"
	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// Fast forward (turns.Service.FastForward): members see the button on
// the game page while its creator allows it (Universe.AllowForward); it
// works once every member has played on the game's date, and until
// then says who it waits on (fellow members: they see each other's
// names on the page anyway). Pressed, it runs in the background
// (internal/forwards) and the page shows its progress, live, instead
// of the button until it ends.

// forwardInfo is the game page's fast forward button, and the latest
// fast forward's progress.
type forwardInfo struct {
	Show    bool     // the member gets the button
	Waiting []string // members yet to play today; the button is off until there are none
	// Job is the latest fast forward, for members, while it runs and
	// after, until the game is next played (nil: none to show).
	Job *forwards.Job
}

// Running says whether a fast forward is under way: the page shows its
// progress instead of the button.
func (f forwardInfo) Running() bool { return f.Job != nil && !f.Job.Over() }

// forwardWait is how long pressing the button waits for the work to
// begin, so a refusal (someone on, someone yet to play) is an error
// page as before; past it the page shows the progress.
var forwardWait = 10 * time.Second

// gameForward is the button for the asking member. The service checks
// again under the lease, against the game's own date.
func (s *Server) gameForward(r *http.Request, u *universes.Universe) forwardInfo {
	if _, ok := s.play.(play.Forwarder); !ok || u.Role == "" {
		return forwardInfo{}
	}
	var f forwardInfo
	j, err := forwards.Get(r.Context(), s.auth.Pool, u.ID)
	if err != nil {
		log.Error("twmp: fast forward job", "universe", u.ID, "err", err)
	}
	// A fast forward shows until the game is next played; the work
	// after a call, only while it runs (its log was on the play page).
	switch {
	case j == nil:
	case !j.Over():
		f.Job = j
	case j.Kind == forwards.KindForward && (j.StartedAt.After(u.LastActiveAt) || j.UpdatedAt.After(u.LastActiveAt)):
		f.Job = j
	}
	if f.Running() || u.OnNow != "" || u.Over() || !u.AllowForward {
		return f
	}
	st, err := universes.ForwardState(r.Context(), s.auth.Pool, u.ID, u.GameToday(time.Now()))
	if err != nil {
		log.Error("twmp: fast forward state", "universe", u.ID, "err", err)
		return f
	}
	f.Show, f.Waiting = st.Open, st.Waiting
	return f
}

// forwardRefusal is the status and message for a fast forward the game
// server refused or failed.
func forwardRefusal(err error) (int, string) {
	switch {
	case errors.Is(err, play.ErrBusy):
		return http.StatusConflict, "Someone is on the game. Try again when they hang up."
	case errors.Is(err, play.ErrNotMember):
		return http.StatusForbidden, "Join this game first."
	case errors.Is(err, play.ErrNotFound):
		return http.StatusNotFound, "There's no such game."
	case errors.Is(err, play.ErrAwaitingChoice):
		return http.StatusConflict, "The game has a result. Its owner chooses whether play goes on."
	case errors.Is(err, play.ErrNoForward), errors.Is(err, play.ErrGameOver), errors.Is(err, play.ErrNotReady):
		return http.StatusConflict, "The game can fast forward once every player has played today."
	case errors.Is(err, play.ErrRestarting):
		return http.StatusServiceUnavailable, "The server is restarting. Try again in a moment."
	}
	return http.StatusInternalServerError, "Couldn't fast forward. Please try again."
}

func forwardMessage(err error) string {
	_, msg := forwardRefusal(err)
	return msg
}

// forwardResult is what the page says once the game has moved on.
func (s *Server) forwardResult(ctx context.Context, universeID, userID string) string {
	u, err := universes.Get(ctx, s.auth.Pool, universeID, userID)
	if err != nil {
		return "The game moved on a day."
	}
	return "It's " + u.GameToday(time.Now()).Format("Monday, January 2, 2006") + " in this game."
}

// fastForward starts moving the game on a day for a member: the rivals
// play theirs, then the night runs. It runs in the background
// (forwards.Runner); the game page shows its progress.
func (s *Server) fastForward(w http.ResponseWriter, r *http.Request) {
	u := s.loadGame(w, r)
	if u == nil {
		return
	}
	f, ok := s.play.(play.Forwarder)
	if !ok || !u.AllowForward {
		http.NotFound(w, r)
		return
	}
	if u.Role == "" {
		s.errorPage(w, r, http.StatusForbidden, "Join this game first.")
		return
	}
	began, err := s.forwards.Start(r.Context(), f, u.ID, auth.From(r.Context()).User.ID)
	if errors.Is(err, forwards.ErrRunning) {
		s.errorPage(w, r, http.StatusConflict, "A fast forward is already running for this game.")
		return
	}
	if err != nil {
		log.Error("twmp: start fast forward", "universe", u.ID, "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't fast forward. Please try again.")
		return
	}
	select {
	case err = <-began:
	case <-time.After(forwardWait):
	case <-r.Context().Done():
		return // the job goes on
	}
	if err != nil {
		// Refused before it began: nothing changed, and the player hears
		// of it here, not on the page.
		if derr := forwards.Drop(context.WithoutCancel(r.Context()), s.auth.Pool, u.ID); derr != nil {
			log.Error("twmp: drop refused fast forward", "universe", u.ID, "err", derr)
		}
		code, msg := forwardRefusal(err)
		if code == http.StatusNotFound {
			http.NotFound(w, r)
			return
		}
		s.errorPage(w, r, code, msg)
		return
	}
	http.Redirect(w, r, "/games/"+u.ID+"#forward", http.StatusSeeOther)
}

// forwardJSON is a game job's progress for app.js: a fast forward's,
// or the work after a call's, which the play page shows under NO
// CARRIER (play.js).
type forwardJSON struct {
	State string          `json:"state"` // forwards' states, or "none"
	Kind  string          `json:"kind,omitempty"`
	Title string          `json:"title,omitempty"`
	Age   int             `json:"age"` // seconds since it last changed
	Lines []forwards.Line `json:"lines"`
	// Ending is the member's ending to play, once the job is over and
	// the game has a result they haven't seen (games_ending.go): the
	// play page plays it after the call that decided the game.
	Ending string `json:"ending,omitempty"`
}

// forwardStatus is the game's latest fast forward as JSON, which app.js
// polls while it runs to move the bar and the log, reloading the page
// when it ends. Members only.
func (s *Server) forwardStatus(w http.ResponseWriter, r *http.Request) {
	u := s.loadGame(w, r)
	if u == nil {
		return
	}
	if u.Role == "" {
		s.errorPage(w, r, http.StatusForbidden, "Join this game first.")
		return
	}
	j, err := forwards.Get(r.Context(), s.auth.Pool, u.ID)
	if err != nil {
		log.Error("twmp: fast forward job", "universe", u.ID, "err", err)
		http.Error(w, "error", http.StatusInternalServerError)
		return
	}
	out := forwardJSON{State: "none"}
	if j != nil {
		out = forwardJSON{State: j.State, Kind: j.Kind, Title: j.Title(), Age: int(time.Since(j.UpdatedAt).Seconds()),
			Lines: j.Progress.Lines}
		if j.Over() {
			unseen, err := victory.Unseen(r.Context(), s.auth.Pool, u.ID, auth.From(r.Context()).User.ID)
			if err != nil {
				log.Error("twmp: ending seen", "universe", u.ID, "err", err)
			}
			if unseen {
				out.Ending = "/games/" + u.ID + "/ending.json"
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(out)
}

// CallEnd tracks the work after a player's call (turns.Service.CallEnd)
// as a job, whose log the play page shows under NO CARRIER and the game
// page while it runs.
func (s *Server) CallEnd(universeID, userID string) (func(play.ForwardStep), func(error)) {
	return s.forwards.Call(universeID, userID)
}

// WaitForwards waits, until ctx ends, for fast forwards under way, as
// the server stops.
func (s *Server) WaitForwards(ctx context.Context) error { return s.forwards.Wait(ctx) }

// setForward is the game creator's switch for fast forward.
func (s *Server) setForward(w http.ResponseWriter, r *http.Request, u *universes.Universe) {
	on := r.PostFormValue("allow_forward") != ""
	if err := universes.SetForward(r.Context(), s.auth.Pool, u.ID, on); err != nil {
		log.Error("twmp: set fast forward", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't save that. Please try again.")
		return
	}
	log.Info("twmp: fast forward", "universe", u.ID, "by", auth.From(r.Context()).User.ID, "on", on)
	http.Redirect(w, r, editURL(u.ID, "forwarding"), http.StatusSeeOther)
}
