package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/play"
	"github.com/mrdon/twvault/twmp/internal/saves"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// A game's saves (package saves): its owner sees every save, newest
// first, can name one, and can load one, which undoes everything after
// it for everyone. Hanging up saves, so there is no Save button. All
// owner only (ownerOnly); a load is audit-logged by saves.Load.

func (s *Server) savesRoutes(mux *http.ServeMux) {
	user := func(h http.HandlerFunc) http.Handler { return auth.RequireUser(h) }
	mux.Handle("GET /games/{id}/saves", user(s.ownerOnly(s.savesPage)))
	mux.Handle("GET /games/{id}/saves/{seq}", user(s.ownerOnly(s.loadConfirm)))
	mux.Handle("POST /games/{id}/saves/{seq}/load", user(s.ownerOnly(s.loadSave)))
	mux.Handle("POST /games/{id}/saves/{seq}/label", user(s.ownerOnly(s.labelSave)))
}

// savesPerPage is how many saves the page lists at a time.
const savesPerPage = 50

type savesData struct {
	U       *universes.Universe
	Saves   []saves.Save
	Earlier []saves.Save // saves from before loading existed, on the last page
	Older   int          // the before= of the next page, 0 for none
	Newer   bool         // this isn't the first page
	Max     int          // the longest label
}

func (s *Server) saveStore() *saves.Store {
	st := &saves.Store{Pool: s.auth.Pool}
	if s.games != nil {
		st.Blobs = s.games.Blobs
	}
	return st
}

func (s *Server) savesPage(w http.ResponseWriter, r *http.Request, u *universes.Universe) {
	ctx := r.Context()
	before, _ := strconv.Atoi(r.URL.Query().Get("before"))
	d := savesData{U: u, Newer: before > 0, Max: saves.MaxLabel}
	list, err := saves.List(ctx, s.auth.Pool, u.ID, before, savesPerPage+1)
	if err != nil {
		log.Error("twmp: list saves", "universe", u.ID, "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't list the saves. Please try again.")
		return
	}
	if len(list) > savesPerPage {
		list = list[:savesPerPage]
		d.Older = list[len(list)-1].Seq
	}
	d.Saves = list
	if d.Older == 0 && s.games != nil && s.games.Blobs != nil {
		keys, err := s.games.Blobs.List(ctx, "universes/"+u.ID+"/snap-")
		if err == nil {
			d.Earlier, err = saves.Earlier(ctx, s.auth.Pool, u.ID, keys)
		}
		if err != nil {
			log.Error("twmp: list earlier saves", "universe", u.ID, "err", err)
		}
	}
	s.render(w, r, http.StatusOK, "saves", page{Title: "Saves: " + u.Name, Nav: "games", Data: d})
}

// pathSave is the save named in the path, or false after an error page.
func (s *Server) pathSave(w http.ResponseWriter, r *http.Request, u *universes.Universe) (saves.Save, bool) {
	seq, err := strconv.Atoi(r.PathValue("seq"))
	if err == nil && seq >= 0 {
		var sv saves.Save
		sv, err = saves.Get(r.Context(), s.auth.Pool, u.ID, seq)
		if err == nil {
			return sv, true
		}
	}
	if err != nil && !errors.Is(err, saves.ErrNotFound) && !errors.Is(err, strconv.ErrSyntax) {
		log.Error("twmp: get save", "universe", u.ID, "err", err)
	}
	s.errorPage(w, r, http.StatusNotFound, "There's no such save.")
	return saves.Save{}, false
}

type loadData struct {
	U     *universes.Universe
	Save  saves.Save
	After []saves.Save // what loading it undoes, newest first
	More  int          // saves after those listed
}

// loadAfterShown is how many of the saves a load undoes are listed.
const loadAfterShown = 20

// loadConfirm says what loading the save undoes, and asks.
func (s *Server) loadConfirm(w http.ResponseWriter, r *http.Request, u *universes.Universe) {
	sv, ok := s.pathSave(w, r, u)
	if !ok {
		return
	}
	d := loadData{U: u, Save: sv}
	after, err := saves.After(r.Context(), s.auth.Pool, u.ID, sv.Seq)
	if err != nil {
		log.Error("twmp: saves after", "universe", u.ID, "err", err)
	}
	if len(after) > loadAfterShown {
		d.More = len(after) - loadAfterShown
		after = after[:loadAfterShown]
	}
	d.After = after
	s.render(w, r, http.StatusOK, "save_load", page{Title: "Load a save: " + u.Name, Nav: "games", Data: d})
}

func (s *Server) loadSave(w http.ResponseWriter, r *http.Request, u *universes.Universe) {
	sv, ok := s.pathSave(w, r, u)
	if !ok {
		return
	}
	ld, ok := s.play.(play.Loader)
	if !ok {
		s.errorPage(w, r, http.StatusServiceUnavailable, "Loading saves is off on this server.")
		return
	}
	err := ld.LoadSave(r.Context(), u.ID, sv.Seq, auth.From(r.Context()).User.ID)
	switch {
	case err == nil:
		log.Info("twmp: save loaded", "universe", u.ID, "seq", sv.Seq)
		http.Redirect(w, r, "/games/"+u.ID+"/saves?ok=loaded", http.StatusSeeOther)
	case errors.Is(err, play.ErrRestarting):
		s.errorPage(w, r, http.StatusServiceUnavailable, "The server is restarting. Try again in a moment.")
	case errors.Is(err, saves.ErrBusy), errors.Is(err, saves.ErrSuspended), errors.Is(err, saves.ErrCurrent):
		s.errorPage(w, r, http.StatusConflict, sentence(err.Error()))
	case errors.Is(err, saves.ErrNotLoadable):
		s.errorPage(w, r, http.StatusBadRequest, sentence(err.Error()))
	default:
		log.Error("twmp: load save", "universe", u.ID, "seq", sv.Seq, "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't load the save. The game is as it was.")
	}
}

func (s *Server) labelSave(w http.ResponseWriter, r *http.Request, u *universes.Universe) {
	sv, ok := s.pathSave(w, r, u)
	if !ok {
		return
	}
	err := saves.SetLabel(r.Context(), s.auth.Pool, u.ID, sv.Seq, strings.TrimSpace(r.PostFormValue("label")))
	if errors.Is(err, saves.ErrLabel) {
		s.errorPage(w, r, http.StatusBadRequest, sentence(err.Error()))
		return
	}
	if err != nil {
		log.Error("twmp: label save", "universe", u.ID, "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't save the label. Please try again.")
		return
	}
	http.Redirect(w, r, "/games/"+u.ID+"/saves?ok=label#save-"+strconv.Itoa(sv.Seq), http.StatusSeeOther)
}
