package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/twmp/internal/admin"
	"github.com/mrdon/twvault/twmp/internal/sitecfg"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

const gamesPerPage = 50

func (s *Server) adminSettings(w http.ResponseWriter, r *http.Request) {
	s.showAdminSettings(w, r, http.StatusOK, "")
}

func (s *Server) showAdminSettings(w http.ResponseWriter, r *http.Request, status int, problem string) {
	vals, err := s.site.All(r.Context())
	if err != nil {
		s.adminError(w, r, err)
		return
	}
	s.render(w, r, status, "admin_settings", page{Title: "Settings", Nav: "settings", Error: problem, Data: vals})
}

func (s *Server) adminSetSetting(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	d, ok := sitecfg.Lookup(key)
	if !ok {
		http.NotFound(w, r)
		return
	}
	var v *int
	done := "reset"
	if r.PostFormValue("action") != "reset" {
		n, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue("value")))
		if err == nil {
			err = d.Check(n)
		}
		if err != nil {
			s.showAdminSettings(w, r, http.StatusBadRequest, sentence(d.Name+" needs a whole number from "+
				strconv.Itoa(d.Min)+" to "+strconv.Itoa(d.Max)))
			return
		}
		v, done = &n, "setting"
	}
	if err := s.admin.SetSetting(r.Context(), actorID(r), key, v); err != nil {
		s.adminError(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/settings?ok="+done, http.StatusSeeOther)
}

func (s *Server) adminGames(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	pageNo, _ := strconv.Atoi(r.URL.Query().Get("page"))
	pageNo = max(pageNo, 1)
	list, err := universes.Search(r.Context(), s.auth.Pool, q, gamesPerPage+1, (pageNo-1)*gamesPerPage)
	if err != nil {
		s.adminError(w, r, err)
		return
	}
	more := len(list) > gamesPerPage
	if more {
		list = list[:gamesPerPage]
	}
	s.render(w, r, http.StatusOK, "admin_games", page{Title: "Games", Nav: "agames",
		Data: map[string]any{"Q": q, "Games": list, "Page": pageNo, "Prev": pageNo - 1, "Next": pageNo + 1, "More": more}})
}

func (s *Server) adminDeleteGame(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID(id) {
		http.NotFound(w, r)
		return
	}
	err := s.admin.DeleteUniverse(r.Context(), actorID(r), id)
	if err != nil && !errors.Is(err, admin.ErrNoGame) {
		s.adminError(w, r, err)
		return
	}
	s.games.RemoveFiles(r.Context(), id)
	http.Redirect(w, r, "/admin/games?ok=gamegone", http.StatusSeeOther)
}
