package web

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/blob"
	"github.com/mrdon/twvault/twmp/internal/replays"
	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// The game page once a game is over (docs/victories.md, "After the
// end"): a banner with the result, the podium, the race day by day and
// the best moments. The podium and the race are everyone's census, so
// they show when the stats do (statsVisible): not while a game its
// owner kept going is still played, when the page has only the result.
// The moments are highlights, private unless published: the viewer sees
// published ones and their own (replays.Visible).

// bestMoments is how many moments the strip shows at most.
const bestMoments = 5

// finishView is the game page's end of the game.
type finishView struct {
	// Lead is the result's text up to the winner's name (shown bold,
	// Winner), Rest the rest; Day "Day 27 of 30."
	Lead, Winner, Rest, Day string
	// Awaiting: the owner hasn't chosen to keep playing or end it.
	Awaiting bool
	Podium   []victory.Place
	Race     *victory.Race
	Moments  []momentCard
	Scores   *victory.ScoreTable
}

// momentCard is a highlight's card: the best moments, the published
// highlights. Its thumbnail is the clip's first frame (thumb.png).
type momentCard struct {
	Game, ID, Kind, Text, Sub, Len string
	Clip                           bool
	Day                            int
}

// gameFinish is the game page's end of game u with result res, which
// the caller has checked may be shown (statsVisible).
func (s *Server) gameFinish(r *http.Request, u *universes.Universe, res *victory.Result) *finishView {
	ctx := r.Context()
	var blobs blob.Store
	if s.games != nil && s.games.Blobs != nil {
		blobs = s.games.Blobs
	}
	if err := victory.ReadyStats(ctx, s.auth.Pool, blobs, u.ID); err != nil {
		log.Error("twmp: ready stats", "universe", u.ID, "err", err) // show what there is
	}
	f, err := victory.FinishOf(ctx, s.auth.Pool, u.ID, u.Victory, res)
	if err != nil || f == nil {
		if err != nil {
			log.Error("twmp: game finish", "universe", u.ID, "err", err)
		}
		return nil
	}
	v := &finishView{Podium: f.Podium, Race: f.Race, Rest: res.Text, Scores: f.Scores, Awaiting: res.Awaiting()}
	if w := res.Winner; w != "" && strings.HasPrefix(res.Text, w) {
		v.Winner, v.Rest = w, strings.TrimPrefix(res.Text, w)
	}
	if day := max(res.Day, f.Facts.Day); day > 0 {
		v.Day = "Day " + strconv.Itoa(day)
		if u.Victory != nil && !u.Victory.Endless {
			v.Day += " of " + strconv.Itoa(u.Victory.Days)
		}
		v.Day += "."
	}
	if s.replays != nil {
		hs, err := replays.Visible(ctx, s.auth.Pool, u.ID, viewer(r), 5000)
		if err != nil {
			log.Error("twmp: visible highlights", "universe", u.ID, "err", err)
		}
		places := map[string]int{}
		for i, t := range f.Facts.Traders {
			places[strings.ToLower(t.Name)] = i + 1
		}
		for _, h := range replays.Best(hs, f.DayOf, bestMoments, places) {
			v.Moments = append(v.Moments, momentOf(h, viewer(r), f.DayOf(h.CreatedAt)))
		}
	}
	return v
}

// momentOf is highlight h's card for viewerID, on game day day.
func momentOf(h *replays.Highlight, viewerID string, day int) momentCard {
	c := momentCard{Game: h.UniverseID, ID: h.ID, Kind: h.Kind, Day: day, Clip: h.Kind == replays.KindClip,
		Len: clockOf(h.LengthMS())}
	if c.Clip {
		c.Text = "“" + h.Text + "”"
		c.Sub = "Clip by " + h.Player
	} else {
		c.Text = h.TextFor(viewerID)
	}
	return c
}

// clockOf is a length as "0:14".
func clockOf(ms int64) string {
	sec := max(ms/1000, 0)
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

// gameScores is the Score tab of game u: exact, with parts, once its
// stats show (statsVisible: the finish has them); until then the
// published score, totals only, daily (victory.PublicScores):
// the one thing from the census shown while a game is live.
func (s *Server) gameScores(r *http.Request, u *universes.Universe, f *finishView, over bool) *victory.ScoreTable {
	if u.Victory == nil {
		return nil
	}
	if over {
		if f != nil {
			return f.Scores
		}
		return nil
	}
	t, err := victory.PublicScores(r.Context(), s.auth.Pool, u.ID)
	if err != nil {
		log.Error("twmp: public scores", "universe", u.ID, "err", err)
	}
	return t
}
