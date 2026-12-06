package web

import (
	"errors"
	"net/http"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/admin"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/helpers"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// helperSwitch fills the "allowhelpers" toggles, on the new-game form
// and the game's settings: Allow for the period helpers, Assist for
// Kelvin Helper.
type helperSwitch struct {
	Allow   bool
	Assist  bool
	Helpers []helpers.Helper
}

func (d newGameData) HelperSwitch() helperSwitch {
	return helperSwitch{d.AllowHelpers, d.AllowAssist, d.Helpers}
}
func (d gameData) HelperSwitch() helperSwitch {
	return helperSwitch{d.U.AllowHelpers, d.U.AllowAssist, d.Helpers}
}

// setAllowHelpers is the game creator's switches for helpers. They can
// change any time, unlike the Big Bang's settings: they only decide what
// the next calls run.
func (s *Server) setAllowHelpers(w http.ResponseWriter, r *http.Request, u *universes.Universe) {
	allow := universes.Helpers{Period: r.PostFormValue("allow_helpers") != "", Assist: r.PostFormValue("allow_assist") != ""}
	if err := universes.SetHelpers(r.Context(), s.auth.Pool, u.ID, allow); err != nil {
		log.Error("twmp: set allow helpers", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't save that. Please try again.")
		return
	}
	http.Redirect(w, r, "/games/"+u.ID+"?ok=helpers", http.StatusSeeOther)
}

// deleteGame lets the game's owner remove it, as a sysop can: the row
// (members, turns and replays go with it), then its files.
func (s *Server) deleteGame(w http.ResponseWriter, r *http.Request, u *universes.Universe) {
	if err := s.admin.DeleteUniverse(r.Context(), actorID(r), u.ID); err != nil && !errors.Is(err, admin.ErrNoGame) {
		log.Error("twmp: delete game", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't delete the game. Please try again.")
		return
	}
	s.games.RemoveFiles(r.Context(), u.ID)
	http.Redirect(w, r, "/games?ok=gamegone", http.StatusSeeOther)
}

// chooseHelper records which helper (or none) the member plays through
// in this game.
func (s *Server) chooseHelper(w http.ResponseWriter, r *http.Request) {
	u := s.loadGame(w, r)
	if u == nil {
		return
	}
	if u.Role == "" {
		s.errorPage(w, r, http.StatusForbidden, "Join this game first.")
		return
	}
	if !u.AllowHelpers {
		s.errorPage(w, r, http.StatusForbidden, "This game doesn't allow helpers.")
		return
	}
	err := universes.SetHelper(r.Context(), s.auth.Pool, u.ID, auth.From(r.Context()).User.ID, r.PostFormValue("helper"))
	switch {
	case errors.Is(err, universes.ErrNoSuchHelper):
		s.errorPage(w, r, http.StatusBadRequest, "Choose a helper from the list.")
		return
	case err != nil:
		log.Error("twmp: choose helper", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't save that. Please try again.")
		return
	}
	http.Redirect(w, r, "/games/"+u.ID+"?ok=helper", http.StatusSeeOther)
}
