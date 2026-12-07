package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/twmp/internal/feedback"
)

// The feedback box's entries for a sysop (docs/helper.md, "Feedback for
// agents"): a list, one entry's words, picture and state, its JSON (the
// same as `twmp feedback show`), and marking it handled. Admin-only, as
// the rest of /admin.

const feedbackPerPage = 50

func (s *Server) adminFeedbackRoutes(h func(string, http.HandlerFunc)) {
	h("GET /admin/feedback", s.adminFeedbackList)
	h("GET /admin/feedback/{id}", s.adminFeedbackEntry) // and {id}.json
	h("GET /admin/feedback/{id}/picture.png", s.adminFeedbackPicture)
	h("POST /admin/feedback/{id}/handled", s.adminFeedbackHandled)
}

func (s *Server) feedbackStore() *feedback.Store { return &feedback.Store{Pool: s.auth.Pool} }

type feedbackRow struct {
	feedback.Summary
	First string // the words' first line, shortened
}

func (s *Server) adminFeedbackList(w http.ResponseWriter, r *http.Request) {
	which := feedback.Which(r.URL.Query().Get("show"))
	switch which {
	case feedback.Open, feedback.Handled:
	case "all":
		which = feedback.All
	default:
		which = feedback.Open
	}
	show := string(which)
	if which == feedback.All {
		show = "all"
	}
	pageNo, _ := strconv.Atoi(r.URL.Query().Get("page"))
	pageNo = max(pageNo, 1)
	list, err := s.feedbackStore().Page(r.Context(), which, feedbackPerPage+1, (pageNo-1)*feedbackPerPage)
	if err != nil {
		s.adminError(w, r, err)
		return
	}
	more := len(list) > feedbackPerPage
	if more {
		list = list[:feedbackPerPage]
	}
	rows := make([]feedbackRow, len(list))
	for i, x := range list {
		rows[i] = feedbackRow{Summary: x, First: firstLine(x.Body, 120)}
	}
	s.render(w, r, http.StatusOK, "admin_feedback", page{Title: "Feedback", Nav: "feedback",
		Data: map[string]any{"Show": show, "Rows": rows, "Prev": pageNo - 1, "Next": pageNo + 1, "More": more}})
}

// firstLine is the words' first non-blank line, cut to n runes.
func firstLine(body string, n int) string {
	for line := range strings.SplitSeq(body, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			if r := []rune(line); len(r) > n {
				return string(r[:n]) + "…"
			}
			return line
		}
	}
	return ""
}

// feedbackState is the part of an entry's state the detail page shows;
// the rest is in its JSON.
type feedbackState struct {
	URL       string `json:"url"`
	Connected bool   `json:"connected"`
	Viewport  *struct {
		W, H int
		DPR  float64 `json:"dpr"`
	} `json:"viewport"`
	Terminal *struct {
		Cols, Rows int
		FontPx     float64 `json:"font_px"`
		W, H       int
	} `json:"terminal"`
	Screen struct {
		Lines []string `json:"lines"`
	} `json:"screen"`
	Transcript string          `json:"transcript"`
	Picture    string          `json:"picture"`
	Regions    json.RawMessage `json:"regions"`
	Helper     *struct {
		View json.RawMessage `json:"view"`
	} `json:"helper"`
	Server struct {
		LiveCall bool            `json:"live_call"`
		HelperOn bool            `json:"helper_on"`
		Events   json.RawMessage `json:"events"`
	} `json:"server"`
}

type adminFeedbackData struct {
	E          feedback.Entry
	S          feedbackState
	Player     string
	Game       string
	HasPicture bool
	Screen     string
	View       string
	Regions    string
	Events     string
	NEvents    int
}

func (s *Server) adminFeedbackEntry(w http.ResponseWriter, r *http.Request) {
	raw := r.PathValue("id")
	asJSON := strings.HasSuffix(raw, ".json")
	e, ok := s.feedbackEntry(w, r, strings.TrimSuffix(raw, ".json"))
	if !ok {
		return
	}
	if asJSON {
		out, err := json.MarshalIndent(e, "", "  ")
		if err != nil {
			s.adminError(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="feedback-`+strconv.FormatInt(e.ID, 10)+`.json"`)
		_, _ = w.Write(append(out, '\n'))
		return
	}
	d := adminFeedbackData{E: e}
	// A state the page mangled still shows the words; the JSON has the rest.
	_ = json.Unmarshal(e.State, &d.S)
	_, picErr := feedback.DecodePicture(d.S.Picture)
	d.HasPicture = picErr == nil
	d.Screen = strings.Join(d.S.Screen.Lines, "\n")
	if d.S.Helper != nil {
		d.View = indentJSON(d.S.Helper.View)
	}
	d.Events = indentJSON(d.S.Server.Events)
	d.Regions = indentJSON(d.S.Regions)
	var evs []json.RawMessage
	if json.Unmarshal(d.S.Server.Events, &evs) == nil {
		d.NEvents = len(evs)
	}
	err := s.auth.Pool.QueryRow(r.Context(), `SELECT coalesce(u.handle, u.display_name, ''), coalesce(g.name, '')
		FROM users u LEFT JOIN universes g ON g.id = $2::uuid WHERE u.id = $1`, e.UserID, nilIfEmpty(e.UniverseID)).
		Scan(&d.Player, &d.Game)
	if err != nil {
		s.adminError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, "admin_feedback_entry", page{Title: "Feedback #" + strconv.FormatInt(e.ID, 10),
		Nav: "feedback", Data: d})
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// indentJSON pretty-prints a JSON value for a <pre>; "" for none.
func indentJSON(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var buf bytes.Buffer
	if json.Indent(&buf, raw, "", "  ") != nil {
		return string(raw)
	}
	return buf.String()
}

// feedbackEntry loads the entry named in the path, or answers 404.
func (s *Server) feedbackEntry(w http.ResponseWriter, r *http.Request, raw string) (feedback.Entry, bool) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 1 {
		s.errorPage(w, r, http.StatusNotFound, "No such feedback.")
		return feedback.Entry{}, false
	}
	e, err := s.feedbackStore().Get(r.Context(), id)
	switch {
	case errors.Is(err, feedback.ErrNotFound):
		s.errorPage(w, r, http.StatusNotFound, "No such feedback.")
		return e, false
	case err != nil:
		s.adminError(w, r, err)
		return e, false
	}
	return e, true
}

// adminFeedbackPicture serves the terminal picture from its own URL: an
// <img> of a 1 MB data URL would bloat the page, and the bytes are
// checked to be a PNG before they reach the browser.
func (s *Server) adminFeedbackPicture(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	png, err := s.feedbackStore().Picture(r.Context(), id)
	switch {
	case errors.Is(err, feedback.ErrNotFound), errors.Is(err, feedback.ErrNoPicture):
		http.NotFound(w, r)
		return
	case err != nil:
		s.adminError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	_, _ = w.Write(png)
}

func (s *Server) adminFeedbackHandled(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	handled := r.PostFormValue("action") != "reopen"
	err = s.feedbackStore().SetHandled(r.Context(), id, handled)
	switch {
	case errors.Is(err, feedback.ErrNotFound):
		s.errorPage(w, r, http.StatusNotFound, "No such feedback.")
		return
	case err != nil:
		s.adminError(w, r, err)
		return
	}
	ok := "fbhandled"
	if !handled {
		ok = "fbreopened"
	}
	http.Redirect(w, r, "/admin/feedback/"+strconv.FormatInt(id, 10)+"?ok="+ok, http.StatusSeeOther)
}
