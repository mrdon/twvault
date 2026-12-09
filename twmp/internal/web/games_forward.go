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

// Fast forward (turns.Service.FastForward): members see the button on
// the game page while its creator allows it (Universe.AllowForward); it
// works once every member has played on the game's date, and until
// then says who it waits on (fellow members: they see each other's
// names on the page anyway).

// forwardInfo is the game page's fast forward button.
type forwardInfo struct {
	Show    bool     // the member gets the button
	Waiting []string // members yet to play today; the button is off until there are none
}

// gameForward is the button for the asking member. The service checks
// again under the lease, against the game's own date.
func (s *Server) gameForward(r *http.Request, u *universes.Universe) forwardInfo {
	if _, ok := s.play.(play.Forwarder); !ok || u.Role == "" || u.OnNow != "" || u.Over() || !u.AllowForward {
		return forwardInfo{}
	}
	f, err := universes.ForwardState(r.Context(), s.auth.Pool, u.ID, u.GameToday(time.Now()))
	if err != nil {
		log.Error("twmp: fast forward state", "universe", u.ID, "err", err)
		return forwardInfo{}
	}
	return forwardInfo{Show: f.Open, Waiting: f.Waiting}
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
	if !ok || !u.AllowForward {
		http.NotFound(w, r)
		return
	}
	if u.Role == "" {
		s.errorPage(w, r, http.StatusForbidden, "Join this game first.")
		return
	}
	err := f.FastForward(r.Context(), u.ID, auth.From(r.Context()).User.ID, nil)
	switch {
	case errors.Is(err, play.ErrBusy):
		s.errorPage(w, r, http.StatusConflict, "Someone is on the game. Try again when they hang up.")
		return
	case errors.Is(err, play.ErrNotMember):
		s.errorPage(w, r, http.StatusForbidden, "Join this game first.")
		return
	case errors.Is(err, play.ErrNotFound):
		http.NotFound(w, r)
		return
	case errors.Is(err, play.ErrNoForward), errors.Is(err, play.ErrGameOver), errors.Is(err, play.ErrNotReady):
		s.errorPage(w, r, http.StatusConflict, "The game can fast forward once every player has played today.")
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
