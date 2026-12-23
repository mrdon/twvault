package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"time"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/news"
	"github.com/mrdon/twvault/twmp/internal/replays"
	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// The game's feed: what a player may see while others take their turns.
// The rule (docs/vision.md, fog of war): what the game shows every player
// anyway (the Daily Journal and trader rankings, internal/news), plus
// what another player chose to share (published highlights). Nothing
// else. A published highlight is watched as its own moment only
// (replays.Window), never the rest of its turn.

func (s *Server) feedRoutes(mux *http.ServeMux) {
	if s.replays == nil {
		return
	}
	user := func(h http.HandlerFunc) http.Handler { return auth.RequireUser(h) }
	mux.Handle("POST /games/{id}/highlights/{hl}/publish", user(s.publish(true)))
	mux.Handle("POST /games/{id}/highlights/{hl}/unpublish", user(s.publish(false)))
	// Published highlights of a public game are its shop window: they
	// work signed out, as share links do.
	mux.HandleFunc("GET /games/{id}/highlights", s.highlightsPage)
	mux.HandleFunc("GET /games/{id}/highlights/{hl}", s.highlightPage)
	mux.HandleFunc("GET /games/{id}/highlights/{hl}/window", s.highlightWindow)
	mux.HandleFunc("GET /games/{id}/highlights/{hl}/clip.gif", s.clipDownload)
	mux.HandleFunc("GET /games/{id}/highlights/{hl}/thumb.png", s.highlightThumb)
}

// viewer is the caller's user ID, "" when signed out.
func viewer(r *http.Request) string {
	if p := auth.From(r.Context()); p != nil && p.User != nil {
		return p.User.ID
	}
	return ""
}

// viewGame loads the game for anyone who may look at it: its members,
// and, for a public game, everyone, signed in or not. Others get a 404,
// so private games can't be discovered by id.
func (s *Server) viewGame(w http.ResponseWriter, r *http.Request) *universes.Universe {
	id := r.PathValue("id")
	if !validID(id) {
		http.NotFound(w, r)
		return nil
	}
	u, err := universes.Get(r.Context(), s.auth.Pool, id, viewer(r))
	if err == nil && u.Victory != nil && u.Over() && u.EndedAt == nil && !u.Awaiting {
		// Its last day has ended (at midnight, say, with no call or fast
		// forward to settle it) but nobody has said who won: settle it,
		// so the page has the result.
		if serr := (&victory.Referee{Pool: s.auth.Pool}).SettleGame(r.Context(), id, time.Now()); serr != nil {
			log.Error("twmp: settle game", "universe", id, "err", serr)
		} else {
			u, err = universes.Get(r.Context(), s.auth.Pool, id, viewer(r))
		}
	}
	if errors.Is(err, universes.ErrNotFound) || err == nil && u.Role == "" && u.Visibility != universes.Public {
		s.errorPage(w, r, http.StatusNotFound, "There's no such game, or it's private.")
		return nil
	}
	if err != nil {
		log.Error("twmp: load game", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't load the game. Please try again.")
		return nil
	}
	return u
}

// canWatch: a player's own highlights, and highlights their player
// published, to anyone who may see the game (viewGame checked that).
func canWatch(u *universes.Universe, h *replays.Highlight, viewerID string) bool {
	if h.UniverseID != u.ID {
		return false
	}
	return viewerID != "" && viewerID == h.UserID || h.Published
}

// watchable loads the {hl} highlight if the caller may watch it.
func (s *Server) watchable(w http.ResponseWriter, r *http.Request) (*universes.Universe, *replays.Highlight) {
	u := s.viewGame(w, r)
	if u == nil {
		return nil, nil
	}
	h, err := replays.GetHighlight(r.Context(), s.auth.Pool, r.PathValue("hl"))
	if err == nil && !canWatch(u, h, viewer(r)) {
		err = replays.ErrNotFound
	}
	if err != nil {
		s.notFound(w, r, err)
		return nil, nil
	}
	return u, h
}

func (s *Server) publish(on bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, h := s.highlight(w, r) // the player's own only
		if h == nil {
			return
		}
		if err := replays.SetPublished(r.Context(), s.auth.Pool, h.ID, h.UserID, on); err != nil {
			s.notFound(w, r, err)
			return
		}
		ok := "published"
		if !on {
			ok = "unpublished"
		}
		http.Redirect(w, r, "/games/"+u.ID+"/happened?ok="+ok+"#moments", http.StatusSeeOther)
	}
}

func init() {
	notices["published"] = "Published: everyone in the game can watch it now."
	notices["unpublished"] = "Unpublished."
}

type highlightsData struct {
	U         *universes.Universe
	Published []momentCard
}

func (s *Server) highlightsPage(w http.ResponseWriter, r *http.Request) {
	u := s.viewGame(w, r)
	if u == nil {
		return
	}
	hs, err := replays.Published(r.Context(), s.auth.Pool, u.ID, 100)
	if err != nil {
		log.Error("twmp: published highlights", "universe", u.ID, "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't load the highlights. Please try again.")
		return
	}
	d := highlightsData{U: u}
	for _, h := range hs {
		c := momentOf(h, "", 0)
		if c.Sub == "" {
			c.Sub = h.Player + ", " + h.CreatedAt.Format("Jan 2")
		}
		d.Published = append(d.Published, c)
	}
	s.render(w, r, http.StatusOK, "highlights", page{Title: "Highlights: " + u.Name, Nav: "games", Data: d})
}

type highlightData struct {
	U *universes.Universe
	H *replays.Highlight
}

func (s *Server) highlightPage(w http.ResponseWriter, r *http.Request) {
	u, h := s.watchable(w, r)
	if h == nil {
		return
	}
	h.Text = h.TextFor(viewer(r))
	s.render(w, r, http.StatusOK, "highlight", page{Title: h.Text, Nav: "games", Data: highlightData{U: u, H: h}})
}

// highlightWindow is the highlight's moment for the viewer, in the
// shape watchScreen gives a whole turn.
func (s *Server) highlightWindow(w http.ResponseWriter, r *http.Request) {
	_, h := s.watchable(w, r)
	if h == nil {
		return
	}
	chunks, dur, err := s.replays.Window(r.Context(), h)
	if err != nil {
		log.Error("twmp: highlight window", "highlight", h.ID, "err", err)
		http.Error(w, "Couldn't load the replay.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		Duration int64           `json:"duration"`
		Chunks   []replays.Chunk `json:"chunks"`
	}{dur, chunks})
}

// feedItem is a line of the feed: a journal entry or a published
// highlight.
type feedItem struct {
	At       time.Time
	News     *news.Item
	HL       *replays.Highlight
	Bulletin *victory.Told // a warning, a win or the end date's result
}

type feedData struct {
	Feed      []feedItem
	Standings *news.Standings
}

// feed gathers what every member of the game may see, newest first.
func (s *Server) feed(ctx context.Context, u *universes.Universe, me string) (feedData, error) {
	var d feedData
	items, err := news.News(ctx, s.auth.Pool, u.ID, 100)
	if err != nil {
		return d, err
	}
	pub, err := replays.Published(ctx, s.auth.Pool, u.ID, 50)
	if err != nil {
		return d, err
	}
	for i := range items {
		d.Feed = append(d.Feed, feedItem{At: items[i].SeenAt, News: &items[i]})
	}
	told(pub, "")
	for _, h := range pub {
		d.Feed = append(d.Feed, feedItem{At: h.PublishedAt, HL: h})
	}
	bs, err := victory.Bulletins(ctx, s.auth.Pool, u.ID, 50)
	if err != nil {
		return d, err
	}
	for i := range bs {
		d.Feed = append(d.Feed, feedItem{At: bs[i].At, Bulletin: &bs[i]})
	}
	sort.SliceStable(d.Feed, func(i, j int) bool { return d.Feed[i].At.After(d.Feed[j].At) })
	d.Standings, err = news.Latest(ctx, s.auth.Pool, u.ID, me)
	return d, err
}

// told words highlights for viewerID (replays.Highlight.TextFor). The
// game's lists pass "": they are about each player, the viewer's own
// included, as everyone else reads them.
func told(hs []*replays.Highlight, viewerID string) {
	for _, h := range hs {
		h.Text = h.TextFor(viewerID)
	}
}

// latestItems is how much of the Daily Log the game page shows.
const latestItems = 6

// latest is the Daily Log's newest few items, for the game page. Someone
// looking at a game they haven't joined sees only its published
// highlights there, as the page always showed them. A failure only
// costs the page that list, so it's logged, not shown.
func (s *Server) latest(ctx context.Context, u *universes.Universe) []feedItem {
	if u.Role == "" {
		pub, err := replays.Published(ctx, s.auth.Pool, u.ID, latestItems)
		if err != nil {
			log.Error("twmp: latest highlights", "universe", u.ID, "err", err)
		}
		told(pub, "")
		out := make([]feedItem, 0, len(pub))
		for _, h := range pub {
			out = append(out, feedItem{At: h.PublishedAt, HL: h})
		}
		return out
	}
	d, err := s.feed(ctx, u, auth.From(ctx).User.ID)
	if err != nil {
		log.Error("twmp: latest log", "universe", u.ID, "err", err)
		return nil
	}
	return d.Feed[:min(len(d.Feed), latestItems)]
}
