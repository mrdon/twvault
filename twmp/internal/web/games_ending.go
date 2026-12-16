package web

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/ending"
	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// A game's result and its endings (docs/victories.md, "When a game is
// won"). The owner chooses to keep playing or end the game from the
// game page (POST .../choice, owner only, audited by victory.Choose).
// Members watch the ending in the product's terminal: on its own page
// (.../ending), which the game page opens by itself the first time,
// and on the play page right after the call that decided it (play.js
// asks the call's job for it: forwardJSON.Ending). The movie itself
// is .../ending.json, the replay viewer's chunk format with pause
// prompts (ending.Movie), made from the facts kept at the result.

func (s *Server) endingRoutes(mux *http.ServeMux) {
	user := func(h http.HandlerFunc) http.Handler { return auth.RequireUser(h) }
	mux.Handle("POST /games/{id}/choice", user(s.ownerOnly(s.chooseResult)))
	mux.Handle("GET /games/{id}/ending", user(s.memberOnly(s.endingPage)))
	mux.Handle("GET /games/{id}/ending.json", user(s.memberOnly(s.endingJSON)))
}

// memberOnly lets only the game's members through.
func (s *Server) memberOnly(h func(http.ResponseWriter, *http.Request, *universes.Universe)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := s.loadGame(w, r)
		if u == nil {
			return
		}
		if u.Role == "" {
			s.errorPage(w, r, http.StatusForbidden, "Join this game first.")
			return
		}
		h(w, r, u)
	}
}

func (s *Server) chooseResult(w http.ResponseWriter, r *http.Request, u *universes.Universe) {
	err := victory.Choose(r.Context(), s.auth.Pool, u.ID, auth.From(r.Context()).User.ID, r.FormValue("choice"))
	switch {
	case errors.Is(err, victory.ErrNoChoice):
		s.errorPage(w, r, http.StatusConflict, "This game has no result waiting for your choice.")
		return
	case errors.Is(err, victory.ErrBadChoice):
		s.errorPage(w, r, http.StatusBadRequest, "Choose to keep playing or end the game.")
		return
	case err != nil:
		log.Error("twmp: choose result", "universe", u.ID, "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't record your choice. Please try again.")
		return
	}
	http.Redirect(w, r, "/games/"+u.ID, http.StatusSeeOther)
}

// endingInfo is the game page's ending: there is one to watch, and
// whether the page plays it by itself (the member hasn't seen it).
type endingInfo struct {
	Has, Auto bool
}

func (s *Server) gameEnding(r *http.Request, u *universes.Universe) endingInfo {
	if u.Role == "" {
		return endingInfo{}
	}
	ctx := r.Context()
	_, ok, err := victory.Facts(ctx, s.auth.Pool, u.ID)
	if err != nil {
		log.Error("twmp: ending facts", "universe", u.ID, "err", err)
	}
	if !ok {
		return endingInfo{}
	}
	unseen, err := victory.Unseen(ctx, s.auth.Pool, u.ID, auth.From(ctx).User.ID)
	if err != nil {
		log.Error("twmp: ending seen", "universe", u.ID, "err", err)
	}
	return endingInfo{Has: true, Auto: unseen}
}

type endingData struct {
	U                  *universes.Universe
	HelperLayout       string
	HelperSkins        string
	Winner, How, Label string
	// Podium: the game page shows it, so the ending's last prompt goes
	// there (not while a game kept going is played: statsVisible).
	Podium bool
}

func (s *Server) endingPage(w http.ResponseWriter, r *http.Request, u *universes.Universe) {
	f, ok, err := victory.Facts(r.Context(), s.auth.Pool, u.ID)
	if err != nil {
		log.Error("twmp: ending facts", "universe", u.ID, "err", err)
	}
	if !ok {
		s.errorPage(w, r, http.StatusNotFound, "This game has no ending yet.")
		return
	}
	d := endingData{U: u, Winner: f.Winner, How: f.How, Label: f.Target.Label}
	if res, err := victory.GameResult(r.Context(), s.auth.Pool, u.ID); err != nil {
		log.Error("twmp: game result", "universe", u.ID, "err", err)
	} else {
		d.Podium = statsVisible(u, res)
	}
	d.HelperLayout, d.HelperSkins = s.helperPrefsAttrs(r)
	s.render(w, r, http.StatusOK, "ending", page{Title: "The ending: " + u.Name, Nav: "games", Data: d})
}

// endingJSON is the member's ending as a movie, paced at a modem's
// speed; fetching it counts as seeing it.
func (s *Server) endingJSON(w http.ResponseWriter, r *http.Request, u *universes.Universe) {
	ctx := r.Context()
	f, ok, err := victory.Facts(ctx, s.auth.Pool, u.ID)
	if err == nil && ok {
		var name string
		userID := auth.From(ctx).User.ID
		if name, err = victory.MemberTrader(ctx, s.auth.Pool, u.ID, userID); err == nil {
			movie := victory.EndingOf(f, name).Pace(ending.Baud)
			if err := victory.Seen(ctx, s.auth.Pool, u.ID, userID); err != nil {
				log.Error("twmp: ending seen", "universe", u.ID, "err", err)
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			json.NewEncoder(w).Encode(movie)
			return
		}
	}
	if err != nil {
		log.Error("twmp: ending", "universe", u.ID, "err", err)
		http.Error(w, "Couldn't load the ending.", http.StatusInternalServerError)
		return
	}
	http.Error(w, "This game has no ending yet.", http.StatusNotFound)
}
