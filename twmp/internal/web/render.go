package web

import (
	"bytes"
	"embed"
	"fmt"
	"hash/fnv"
	"html/template"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/textfmt"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

// page is what every template gets. Page-specific values go in Data.
type page struct {
	Title string
	Nav   string // which top-nav or admin-nav entry is current
	P     *auth.Principal
	CSRF  string
	Dev   bool
	Base  string // the site's public URL, for link previews
	OK    string // a success notice
	Error string // a problem with what the caller just did
	Data  any
}

// parseTemplates builds one template set per page: the shared layout and
// partials (files starting with "_") plus that page's file, so each page
// can define its own "content" block.
func parseTemplates() (map[string]*template.Template, error) {
	partials, err := fs.Glob(templateFS, "templates/_*.html")
	if err != nil {
		return nil, err
	}
	pages, err := fs.Glob(templateFS, "templates/*.html")
	if err != nil {
		return nil, err
	}
	out := map[string]*template.Template{}
	for _, p := range pages {
		name := strings.TrimSuffix(strings.TrimPrefix(p, "templates/"), ".html")
		if strings.HasPrefix(name, "_") {
			continue
		}
		// Partials first: a page's own definitions (e.g. "width") must
		// override the layout's defaults, and later definitions win.
		files := append(slices.Clone(partials), p)
		t, err := template.New(name).Funcs(funcs).ParseFS(templateFS, files...)
		if err != nil {
			return nil, fmt.Errorf("template %s: %w", name, err)
		}
		out[name] = t
	}
	return out, nil
}

// render writes a page. It renders into a buffer first so a template
// error becomes a clean 500 rather than half a page.
func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, name string, pg page) {
	t, ok := s.tmpl[name]
	if !ok {
		http.Error(w, "no such page", http.StatusInternalServerError)
		return
	}
	pg.P = auth.From(r.Context())
	pg.CSRF = auth.CSRFToken(r.Context())
	pg.Dev = s.cfg.Dev
	pg.Base = s.cfg.BaseURL.String()
	if pg.OK == "" {
		pg.OK = notices[r.URL.Query().Get("ok")]
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "layout", pg); err != nil {
		log.Error("twmp: render", "page", name, "err", err)
		http.Error(w, "page error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

// notices are the fixed success messages a redirect can ask for with
// ?ok=key. Fixed strings, so a crafted link can't put words on the page.
var notices = map[string]string{
	"profile":    "Saved.",
	"script":     "Script saved.",
	"scriptgone": "Script deleted.",
	"key":        "Key saved.",
	"keygone":    "Key removed.",
	"model":      "Model saved.",
	"session":    "That session is signed out.",
	"unlinked":   "Login removed.",
	"linked":     "Login linked.",
	"role":       "Roles updated.",
	"disabled":   "Account disabled and signed out everywhere.",
	"enabled":    "Account enabled.",
	"signout":    "Sessions revoked.",
	"visibility": "Saved.",
	"listing":    "Saved.",
	"helpers":    "Saved.",
	"helper":     "Saved.",
	"dayends":    "Saved.",
	"forwarding": "Saved.",
	"loaded":     "Loaded. The game is back at that save for everyone.",
	"label":      "Label saved.",
	"done":       "You're done for today. The day ends when everyone is.",
	"newday":     "Everyone's done: a new day has begun. Your turns are ready.",
	"forward":    "A day has passed. Your turns are ready.",
	"joined":     "Joined.",
	"setting":    "Saved.",
	"reset":      "Setting reset.",
	"gamegone":   "Game deleted.",
	"revoked":    "Link revoked.",
	"fbhandled":  "Marked handled.",
	"fbreopened": "Reopened.",
}

// errorPage shows a friendly problem page.
func (s *Server) errorPage(w http.ResponseWriter, r *http.Request, status int, msg string) {
	s.render(w, r, status, "error", page{Title: "Trouble on the line", Error: msg})
}

var funcs = template.FuncMap{
	"static": staticURL,
	"initial": func(name string) string {
		for _, r := range name {
			return string(unicode.ToUpper(r))
		}
		return "?"
	},
	// avatarClass picks one of seven VGA colours from the name, so each
	// caller keeps the same colour everywhere.
	"avatarClass": func(name string) string {
		h := fnv.New32a()
		h.Write([]byte(strings.ToLower(name)))
		return fmt.Sprintf("c%d", h.Sum32()%7+1)
	},
	"when": func(t any) string {
		switch v := t.(type) {
		case time.Time:
			return ago(v)
		case *time.Time:
			if v == nil {
				return "never"
			}
			return ago(*v)
		}
		return ""
	},
	"device": device,
	"span":   span,
	"comma":  textfmt.Comma[int64],
	"date":   func(t time.Time) string { return t.Format("Jan 2, 2006 3:04 PM") },
	"has": func(list []string, s string) bool {
		for _, x := range list {
			if x == s {
				return true
			}
		}
		return false
	},
}

// ago is a short "how long ago", in the plain words the audience reads
// at a glance.
func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return plural(int(d.Minutes()), "minute") + " ago"
	case d < 24*time.Hour:
		return plural(int(d.Hours()), "hour") + " ago"
	case d < 30*24*time.Hour:
		return plural(int(d.Hours()/24), "day") + " ago"
	}
	return t.Format("Jan 2, 2006")
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}
