package web

import (
	"net/http"

	"github.com/mrdon/twvault/twmp/internal/helpers"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// The game page shows its creator what every player sees; what only the
// creator can change (the listing, sharing, helpers, when the day ends,
// deleting) is on the game's Edit page, which ownerOnly guards, and each
// of those forms comes back to it.

func editURL(id, ok string) string { return "/games/" + id + "/edit?ok=" + ok }

func (s *Server) editGame(w http.ResponseWriter, r *http.Request, u *universes.Universe) {
	d := gameData{U: u, Owner: true, Helpers: helpers.List(), InviteURL: s.inviteURL(r, u.ID)}
	s.render(w, r, http.StatusOK, "game_edit", page{Title: "Edit " + u.Name, Nav: "games", Data: d})
}

func (s *Server) setVisibility(w http.ResponseWriter, r *http.Request, u *universes.Universe) {
	if err := universes.SetVisibility(r.Context(), s.auth.Pool, u.ID, r.PostFormValue("visibility")); err != nil {
		s.errorPage(w, r, http.StatusBadRequest, "Choose public or private.")
		return
	}
	http.Redirect(w, r, editURL(u.ID, "visibility"), http.StatusSeeOther)
}

func (s *Server) setListing(w http.ResponseWriter, r *http.Request, u *universes.Universe) {
	err := universes.SetListing(r.Context(), s.auth.Pool, u.ID, r.PostFormValue("name"), r.PostFormValue("description"))
	if err != nil {
		s.errorPage(w, r, http.StatusBadRequest, sentence(err.Error()))
		return
	}
	http.Redirect(w, r, editURL(u.ID, "listing"), http.StatusSeeOther)
}

func (s *Server) nextArt(w http.ResponseWriter, r *http.Request, u *universes.Universe) {
	if err := universes.NextArt(r.Context(), s.auth.Pool, u.ID); err != nil {
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't change the picture.")
		return
	}
	http.Redirect(w, r, editURL(u.ID, "listing")+"#listing", http.StatusSeeOther)
}
