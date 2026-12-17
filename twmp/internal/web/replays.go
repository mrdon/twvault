package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/mrdon/twvault/internal/clip"
	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/replays"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// What happened, the replay viewer and highlight clips. Fog of war
// (docs/vision.md): while a game runs, a player sees the highlights and
// replays of their own turns only. Every handler here checks that
// through mine, so there is one place to open it up once games can end.
// The one exception, a highlight its player published, is in feed.go.

// SetReplays turns on What happened and the replay viewer.
func (s *Server) SetReplays(r *replays.Service) { s.replays = r }

func (s *Server) replayRoutes(mux *http.ServeMux) {
	if s.replays == nil {
		return
	}
	user := func(h http.HandlerFunc) http.Handler { return auth.RequireUser(h) }
	mux.Handle("GET /games/{id}/happened", user(s.happened))
	mux.Handle("GET /games/{id}/watch/{rec}", user(s.watchPage))
	mux.Handle("GET /games/{id}/watch/{rec}/screen", user(s.watchScreen))
	mux.Handle("POST /games/{id}/watch/{rec}/clip", user(s.saveClip))
	mux.Handle("GET /games/{id}/watch/{rec}/clip/look.png", user(s.clipLook))
	mux.Handle("GET /games/{id}/watch/{rec}/clip/length", user(s.clipLength))
	mux.Handle("POST /games/{id}/highlights/{hl}/share", user(s.shareClip))
	mux.Handle("POST /games/{id}/highlights/{hl}/unshare", user(s.unshareClip))
	// Share links work signed out: they are how a clip leaves the site.
	mux.HandleFunc("GET /c/{token}", s.sharedPage)
	mux.HandleFunc("GET /c/{token}/clip.gif", s.sharedGIF)
}

// mine reports whether the caller may see a turn of ownerID's.
func mine(r *http.Request, ownerID string) bool {
	return auth.From(r.Context()).User.ID == ownerID
}

// kindLabels name highlight kinds in a word or two, as the list shows them.
var kindLabels = map[string]string{
	replays.KindAttack: "Combat", replays.KindAmbush: "Ambushed", replays.KindMines: "Mines",
	replays.KindKill: "Kill", replays.KindDeath: "Destroyed", replays.KindEscape: "Escape pod",
	replays.KindPort: "Port destroyed", replays.KindPlanet: "New planet", replays.KindClaim: "Planet taken",
	replays.KindCapture: "Planet captured", replays.KindBusted: "Busted", replays.KindRobbery: "Robbery", replays.KindTheft: "Theft",
	replays.KindFed: "The Feds", replays.KindReward: "Reward", replays.KindTrade: "Big trade",
	replays.KindRank: "New rank", replays.KindClip: "Clip",
}

func init() {
	funcs["kindLabel"] = func(k string) string {
		if l, ok := kindLabels[k]; ok {
			return l
		}
		return k
	}
	funcs["clock"] = func(ms int64) string {
		s := ms / 1000
		return fmt.Sprintf("%d:%02d", s/60, s%60)
	}
}

type happenedData struct {
	U          *universes.Universe
	Highlights []*replays.Highlight
	Turns      []*replays.Recording
	New        string // the highlight just saved or shared, marked in the list
	ShareURL   string // a share link's URL, less the token
	feedData          // what every member may see (feed.go)
}

// game loads the game for a member: watching is for its players.
func (s *Server) memberGame(w http.ResponseWriter, r *http.Request) *universes.Universe {
	u := s.loadGame(w, r)
	if u == nil {
		return nil
	}
	if u.Role == "" {
		s.errorPage(w, r, http.StatusForbidden, "Join this game first.")
		return nil
	}
	return u
}

// happened is the game log. Anyone who can see the game (a public one
// while browsing) reads the Daily Log and rankings, as a BBS caller could
// read a door's bulletins before playing; a member also sees their own
// key moments and calls.
func (s *Server) happened(w http.ResponseWriter, r *http.Request) {
	u := s.loadGame(w, r)
	if u == nil {
		return
	}
	ctx := r.Context()
	me := auth.From(ctx).User.ID
	hs, err := replays.Highlights(ctx, s.auth.Pool, u.ID, me, 200)
	if err == nil {
		var recs []*replays.Recording
		recs, err = replays.Recordings(ctx, s.auth.Pool, u.ID, me, 50)
		var fd feedData
		if err == nil {
			fd, err = s.feed(ctx, u, me)
		}
		if err == nil {
			s.render(w, r, http.StatusOK, "happened", page{Title: "Game log: " + u.Name, Nav: "games",
				Data: happenedData{U: u, Highlights: hs, Turns: recs, New: r.URL.Query().Get("new"),
					ShareURL: s.cfg.BaseURL.String() + "/c/", feedData: fd}})
			return
		}
	}
	log.Error("twmp: game log", "universe", u.ID, "err", err)
	s.errorPage(w, r, http.StatusInternalServerError, "Couldn't load the game log. Please try again.")
}

// recording loads the {rec} turn of the game for its own player.
func (s *Server) recording(w http.ResponseWriter, r *http.Request) (*universes.Universe, *replays.Recording) {
	u := s.memberGame(w, r)
	if u == nil {
		return nil, nil
	}
	rec, err := replays.GetRecording(r.Context(), s.auth.Pool, r.PathValue("rec"))
	if err == nil && (rec.UniverseID != u.ID || !mine(r, rec.UserID)) {
		err = replays.ErrNotFound
	}
	if err != nil {
		s.notFound(w, r, err)
		return nil, nil
	}
	return u, rec
}

// highlight loads the {hl} highlight of the game for its own player.
func (s *Server) highlight(w http.ResponseWriter, r *http.Request) (*universes.Universe, *replays.Highlight) {
	u := s.memberGame(w, r)
	if u == nil {
		return nil, nil
	}
	h, err := replays.GetHighlight(r.Context(), s.auth.Pool, r.PathValue("hl"))
	if err == nil && (h.UniverseID != u.ID || !mine(r, h.UserID)) {
		err = replays.ErrNotFound
	}
	if err != nil {
		s.notFound(w, r, err)
		return nil, nil
	}
	return u, h
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request, err error) {
	if !errors.Is(err, replays.ErrNotFound) {
		log.Error("twmp: replays", "path", r.URL.Path, "err", err)
	}
	s.errorPage(w, r, http.StatusNotFound, "There's no such replay, or it isn't yours to watch.")
}

type watchData struct {
	U          *universes.Universe
	Rec        *replays.Recording
	Highlight  *replays.Highlight // the moment being watched, if any
	Highlights []*replays.Highlight
	From       int64 // where playing starts, ms
	// The clip range the viewer starts with (replays.StartRange).
	Start, End int64
	Max        int64 // the longest clip, ms
	Default    int64 // the span I and O open, ms (replays.DefaultClip)
	Picker     pickerData
}

func (s *Server) watchPage(w http.ResponseWriter, r *http.Request) {
	u, rec := s.recording(w, r)
	if rec == nil {
		return
	}
	all, err := replays.Highlights(r.Context(), s.auth.Pool, u.ID, rec.UserID, 200)
	if err != nil {
		s.notFound(w, r, err)
		return
	}
	d := watchData{U: u, Rec: rec, Max: replays.MaxClip.Milliseconds(), Default: replays.DefaultClip.Milliseconds()}
	for _, h := range all {
		if h.RecordingID != rec.ID {
			continue
		}
		d.Highlights = append([]*replays.Highlight{h}, d.Highlights...) // in the order they happened
		if h.ID == r.URL.Query().Get("h") {
			d.Highlight, d.From = h, h.StartMS
		}
	}
	d.Start, d.End = replays.StartRange(rec, d.Highlight)
	var plain time.Duration
	if rec.Tagged && d.End > d.Start {
		plain, _ = s.replays.ExportLength(r.Context(), rec, d.Start, d.End, clip.Filters{})
	}
	d.Picker = picker(plain)
	s.render(w, r, http.StatusOK, "watch", page{Title: "Replay: " + u.Name, Nav: "games", Data: d})
}

// watchScreen is the turn's screen output with its times, for the
// viewer to play: {"duration": ms, "chunks": [{"t": ms, "d": base64}]}.
func (s *Server) watchScreen(w http.ResponseWriter, r *http.Request) {
	_, rec := s.recording(w, r)
	if rec == nil {
		return
	}
	if !rec.Tagged {
		http.Error(w, "This call isn't ready to watch yet.", http.StatusConflict)
		return
	}
	chunks, err := s.replays.Screen(r.Context(), rec)
	if err != nil {
		log.Error("twmp: replay screen", "recording", rec.ID, "err", err)
		http.Error(w, "Couldn't load the replay.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		Duration int64           `json:"duration"`
		Chunks   []replays.Chunk `json:"chunks"`
	}{rec.DurationMS, chunks})
}

func (s *Server) clipDownload(w http.ResponseWriter, r *http.Request) {
	_, h := s.watchable(w, r) // the player's own, or published (feed.go)
	if h == nil {
		return
	}
	s.serveGIF(w, r, h, fmt.Sprintf("attachment; filename=\"tw-kelvin-%s.gif\"", gifName.ReplaceAllString(h.Kind, "")))
}

// highlightThumb is the highlight's first frame, PNG (replays.Thumb),
// for whoever may watch it.
func (s *Server) highlightThumb(w http.ResponseWriter, r *http.Request) {
	_, h := s.watchable(w, r)
	if h == nil {
		return
	}
	b, err := s.replays.Thumb(r.Context(), h)
	if err != nil {
		log.Error("twmp: thumbnail", "highlight", h.ID, "err", err)
		http.Error(w, "Couldn't make the thumbnail.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	// Private: unpublishing must stop it showing at shared caches.
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Write(b)
}

var gifName = regexp.MustCompile(`[^a-z_]`)

func (s *Server) serveGIF(w http.ResponseWriter, r *http.Request, h *replays.Highlight, disposition string) {
	b, err := s.replays.GIF(r.Context(), h)
	if err != nil {
		log.Error("twmp: clip", "highlight", h.ID, "err", err)
		http.Error(w, "Couldn't make the clip.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/gif")
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	if disposition != "" {
		w.Header().Set("Content-Disposition", disposition)
	}
	w.Write(b)
}

// shared finds a share link's highlight; nil (and a 404 page) if the
// link is wrong or revoked.
func (s *Server) shared(w http.ResponseWriter, r *http.Request) *replays.Highlight {
	h, err := replays.SharedHighlight(r.Context(), s.auth.Pool, replays.HashShareToken(r.PathValue("token")))
	if err != nil {
		if !errors.Is(err, replays.ErrNotFound) {
			log.Error("twmp: shared clip", "err", err)
		}
		s.errorPage(w, r, http.StatusNotFound, "That clip isn't shared any more.")
		return nil
	}
	return h
}

type sharedData struct {
	H        *replays.Highlight
	PageURL  string
	ImageURL string
}

func (s *Server) sharedPage(w http.ResponseWriter, r *http.Request) {
	h := s.shared(w, r)
	if h == nil {
		return
	}
	h.Text = h.TextFor("") // a share link is read by others
	base := s.cfg.BaseURL.String() + "/c/" + r.PathValue("token")
	s.render(w, r, http.StatusOK, "clip", page{Title: h.Text,
		Data: sharedData{H: h, PageURL: base, ImageURL: base + "/clip.gif"}})
}

func (s *Server) sharedGIF(w http.ResponseWriter, r *http.Request) {
	h := s.shared(w, r)
	if h == nil {
		return
	}
	// Link previews fetch it repeatedly; it never changes. Not "public":
	// a revoked link must stop working at shared caches.
	w.Header().Set("Cache-Control", "private, max-age=3600")
	s.serveGIF(w, r, h, "")
}
