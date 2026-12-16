package web

import (
	"net/http"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/blob"
	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// A game's end-of-game stats, Civ V style (victory.StatsOf;
// docs/victories.md, "Stats"): every trader's census, day by day, and
// whose fighters held which sectors. The game hides all of it while it
// runs, so the page opens only once the game is over (statsVisible), and
// only to its members and owner: a public game's onlookers see its
// highlights, not everyone's numbers.

func (s *Server) statsRoutes(mux *http.ServeMux) {
	mux.Handle("GET /games/{id}/stats", auth.RequireUser(http.HandlerFunc(s.statsPage)))
}

// statsVisible says whether game u's stats may be shown, its result
// res (nil while none): from the result, except while its owner keeps
// the game going (victory.Choose), when the stats wait for its end.
func statsVisible(u *universes.Universe, res *victory.Result) bool {
	// Every trader's census is fair to show once play has stopped, not
	// while a game its owner kept going is still played.
	return u.Victory != nil && res != nil && (res.Ended || !res.Kept())
}

// statsMember says whether userID may see game u's stats: a member or
// the owner.
func statsMember(u *universes.Universe, userID string) bool {
	return u.Role != "" || u.OwnedBy(userID)
}

type statsData struct {
	U      *universes.Universe
	Result *victory.Result
	Stats  *victory.Stats
}

func (s *Server) statsPage(w http.ResponseWriter, r *http.Request) {
	u := s.loadGame(w, r)
	if u == nil {
		return
	}
	ctx := r.Context()
	if !statsMember(u, auth.From(ctx).User.ID) {
		s.errorPage(w, r, http.StatusForbidden, "A game's stats are for its players.")
		return
	}
	res, err := victory.GameResult(ctx, s.auth.Pool, u.ID)
	if err != nil {
		log.Error("twmp: game result", "universe", u.ID, "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't load the stats. Please try again.")
		return
	}
	if !statsVisible(u, res) {
		s.errorPage(w, r, http.StatusForbidden, "The stats show everyone's numbers, so they open once the game is over.")
		return
	}
	var blobs blob.Store
	if s.games != nil && s.games.Blobs != nil {
		blobs = s.games.Blobs
	}
	if err := victory.ReadyStats(ctx, s.auth.Pool, blobs, u.ID); err != nil {
		log.Error("twmp: ready stats", "universe", u.ID, "err", err) // show what there is
	}
	st, err := victory.StatsOf(ctx, s.auth.Pool, u.ID, u.Victory, res)
	if err != nil {
		log.Error("twmp: stats", "universe", u.ID, "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't load the stats. Please try again.")
		return
	}
	s.render(w, r, http.StatusOK, "stats", page{Title: "Stats: " + u.Name, Nav: "games",
		Data: statsData{U: u, Result: res, Stats: st}})
}
