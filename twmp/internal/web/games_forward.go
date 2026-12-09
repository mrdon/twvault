package web

import (
	"errors"
	"net/http"
	"time"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/play"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// Fast forward (turns.Service.FastForward): offered on the game page to
// members once every player is out of turns (universes.ForwardDue) and
// nobody is on.

// forwardDue says whether the game page offers the asking member a
// fast forward. The service checks again under the lease, against the
// game's own date: this is only whether to show the button.
func (s *Server) forwardDue(r *http.Request, u *universes.Universe) bool {
	if _, ok := s.play.(play.Forwarder); !ok || u.Role == "" || u.OnNow != "" || u.Over() {
		return false
	}
	ok, err := universes.ForwardDue(r.Context(), s.auth.Pool, u.ID, u.HostToday(time.Now()))
	if err != nil {
		log.Error("twmp: fast forward due", "universe", u.ID, "err", err)
	}
	return ok
}

// fastForward moves the game on a day for a member: the rivals play
// theirs, then the night runs. It takes a few seconds, while the player
// waits.
func (s *Server) fastForward(w http.ResponseWriter, r *http.Request) {
	u := s.loadGame(w, r)
	if u == nil {
		return
	}
	f, ok := s.play.(play.Forwarder)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if u.Role == "" {
		s.errorPage(w, r, http.StatusForbidden, "Join this game first.")
		return
	}
	err := f.FastForward(r.Context(), u.ID, auth.From(r.Context()).User.ID)
	switch {
	case errors.Is(err, play.ErrBusy):
		s.errorPage(w, r, http.StatusConflict, "Someone is on the game. Try again when they hang up.")
		return
	case errors.Is(err, play.ErrNoForward), errors.Is(err, play.ErrGameOver), errors.Is(err, play.ErrNotReady):
		s.errorPage(w, r, http.StatusConflict, "The game can fast forward once every player is out of turns.")
		return
	case errors.Is(err, play.ErrRestarting):
		s.errorPage(w, r, http.StatusServiceUnavailable, "The server is restarting. Try again in a moment.")
		return
	case err != nil:
		log.Error("twmp: fast forward", "universe", u.ID, "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't fast forward. Please try again.")
		return
	}
	http.Redirect(w, r, "/games/"+u.ID+"?ok=forward", http.StatusSeeOther)
}
