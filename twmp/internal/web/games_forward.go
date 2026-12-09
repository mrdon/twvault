package web

import (
	"errors"
	"net/http"
	"time"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/play"
	"github.com/mrdon/twvault/twmp/internal/sitecfg"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// Fast forward (turns.Service.FastForward): members see the button on
// the game page while the sysop allows it (sitecfg.FastForward); it
// works once every member has played on the game's date, and until
// then says who it waits on (fellow members: they see each other's
// names on the page anyway).

// forwardInfo is the game page's fast forward button.
type forwardInfo struct {
	Show    bool     // the member gets the button
	Waiting []string // members yet to play today; the button is off until there are none
}

// forwardOn reports whether the sysop allows fast forward.
func (s *Server) forwardOn(r *http.Request) bool {
	on, err := s.site.Int(r.Context(), sitecfg.FastForward)
	if err != nil {
		log.Error("twmp: fast forward setting", "err", err)
	}
	return err == nil && on == 1
}

// gameForward is the button for the asking member. The service checks
// again under the lease, against the game's own date.
func (s *Server) gameForward(r *http.Request, u *universes.Universe) forwardInfo {
	if _, ok := s.play.(play.Forwarder); !ok || u.Role == "" || u.OnNow != "" || u.Over() || !s.forwardOn(r) {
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
	if !ok || !s.forwardOn(r) {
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
