// Package web is twmp's server-rendered site: the landing page, sign-in,
// the account page, the games, the Play page's terminal and the /admin
// pages. Pages are html/template with small scripts; templates and static
// files are embedded.
package web

import (
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"strings"

	"github.com/mrdon/twvault/twmp/internal/admin"
	"github.com/mrdon/twvault/twmp/internal/apikeys"
	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/config"
	"github.com/mrdon/twvault/twmp/internal/forwards"
	"github.com/mrdon/twvault/twmp/internal/gameart"
	"github.com/mrdon/twvault/twmp/internal/mail"
	"github.com/mrdon/twvault/twmp/internal/play"
	"github.com/mrdon/twvault/twmp/internal/replays"
	"github.com/mrdon/twvault/twmp/internal/scripts"
	"github.com/mrdon/twvault/twmp/internal/sitecfg"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// Server holds the site's dependencies.
type Server struct {
	cfg       *config.Config
	auth      *auth.Service
	admin     *admin.Admin
	mail      mail.Sender
	providers []*auth.Provider
	tmpl      map[string]*template.Template
	games     *universes.Service
	site      *sitecfg.Store
	play      play.Sessions    // nil: playing is off
	replays   *replays.Service // nil: What happened is off (SetReplays)
	notebooks Notebooks        // nil: the built-in helper is off (SetNotebooks)
	calls     calls            // live calls, for a reload to take over (play_takeover.go)
	forwards  *forwards.Runner // fast forwards under way (games_forward.go)
	scripts   *scripts.Store   // nil: players have no scripts (SetScripts)
	keys      *apikeys.Keys    // players' own API keys; nil or no secret: none
	newWriter func(key, model string, used func(tokens int)) assist.Writer
	// newAnswerer answers game questions; nil: no Ask about the game.
	newAnswerer func(key, model string, used func(tokens int)) assist.Answerer
}

// New builds the site. Providers are the configured social logins (an
// empty list hides the buttons); games creates and runs universes;
// sessions runs the games for the Play page (nil hides it).
func New(cfg *config.Config, a *auth.Service, m mail.Sender, providers []*auth.Provider, games *universes.Service, sessions play.Sessions) (*Server, error) {
	t, err := parseTemplates()
	if err != nil {
		return nil, err
	}
	s := &Server{cfg: cfg, auth: a, admin: &admin.Admin{Pool: a.Pool}, mail: m,
		providers: providers, tmpl: t, games: games, play: sessions,
		site: &sitecfg.Store{DB: a.Pool, Env: cfg.Settings}}
	s.forwards = &forwards.Runner{DB: a.Pool, Message: forwardMessage, Result: s.forwardResult}
	return s, nil
}

// Providers builds the social logins configured in cfg.
func Providers(cfg *config.Config) []*auth.Provider {
	cb := func(name string) string { return cfg.BaseURL.String() + "/auth/" + name + "/callback" }
	var ps []*auth.Provider
	if cfg.Google.Enabled() {
		ps = append(ps, auth.Google(cfg.Google.ClientID, cfg.Google.ClientSecret, cb("google")))
	}
	if cfg.GitHub.Enabled() {
		ps = append(ps, auth.GitHub(cfg.GitHub.ClientID, cfg.GitHub.ClientSecret, cb("github")))
	}
	return ps
}

func (s *Server) provider(name string) *auth.Provider {
	for _, p := range s.providers {
		if p.Name == name {
			return p
		}
	}
	return nil
}

// Handler returns the whole site, middleware included.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "ok") })
	static, _ := fs.Sub(staticFS, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", cacheStatic(http.FileServerFS(static))))
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /{$}", s.home)
	s.aboutRoutes(mux)
	mux.HandleFunc("GET /art/{id}", gameArt)
	s.signinRoutes(mux)
	s.accountRoutes(mux)
	s.helperPrefsRoutes(mux)
	s.scriptRoutes(mux)
	s.bridgeRoutes(mux)
	s.gameRoutes(mux)
	s.savesRoutes(mux)
	s.statsRoutes(mux)
	s.endingRoutes(mux)
	s.playRoutes(mux)
	s.replayRoutes(mux)
	s.feedRoutes(mux)
	s.adminRoutes(mux)

	var h http.Handler = mux
	h = s.needHandle(h)
	h = s.auth.CSRF(h)
	h = s.auth.LoadSession(h)
	h = limitBody(h)
	return securityHeaders(s.cfg.SecureCookies(), s.cfg.Dev, h)
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	if auth.From(r.Context()) != nil {
		http.Redirect(w, r, "/games", http.StatusSeeOther)
		return
	}
	s.render(w, r, http.StatusOK, "home", page{Title: "TradeWars 2002, where v2 never happened", Nav: "home"})
}

// needHandle sends signed-in callers who haven't picked a handle to the
// welcome page first: every other page shows their handle.
func (s *Server) needHandle(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := auth.From(r.Context())
		if p == nil || p.User.Handle != "" || r.Method != http.MethodGet || handleExempt(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		http.Redirect(w, r, "/welcome", http.StatusSeeOther)
	})
}

func handleExempt(path string) bool {
	return path == "/welcome" || path == "/health" || strings.HasPrefix(path, "/static/") ||
		strings.HasPrefix(path, "/art/") ||
		strings.HasPrefix(path, "/auth/") || strings.HasPrefix(path, "/signin")
}

// limitBody caps request bodies, before anything (CSRF's check) parses
// them: every form here is tiny. A pasted script may be as long as a
// script may be, form-encoded (up to three bytes a byte). Feedback (a
// screen, a transcript, a picture) is the one exception; postFeedback
// caps it itself (feedbackReadLimit), and only for a signed-in player.
func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/feedback") {
			next.ServeHTTP(w, r)
			return
		}
		limit := int64(formLimit)
		if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/account/scripts") {
			limit = scriptFormLimit
		}
		if r.ContentLength > limit {
			http.Error(w, "That's too long.", http.StatusRequestEntityTooLarge)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		next.ServeHTTP(w, r)
	})
}

const (
	formLimit       = 64 << 10
	scriptFormLimit = 3*assist.MaxScriptSource + 4<<10
)

// csp allows only this site's own stylesheet, script, font and images,
// plus https avatars from Google and GitHub, and ElevenLabs' realtime
// speech-to-text socket for the Bridge voice (bridge_ears.go). No inline
// script or style: templates use classes, never style attributes.
const csp = "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; " +
	"img-src 'self' data: https:; connect-src 'self' wss://api.elevenlabs.io; form-action 'self'; " +
	"base-uri 'none'; frame-ancestors 'none'"

// devCSP adds the local speech recognizer the Bridge voice uses when it
// is running (bridge-voice-local.js): a WebSocket on this machine only.
// Dev only; config refuses TWMP_DEV off localhost.
var devCSP = strings.Replace(csp, "connect-src 'self'",
	"connect-src 'self' ws://127.0.0.1:8793 http://127.0.0.1:8793", 1)

func securityHeaders(https, dev bool, next http.Handler) http.Handler {
	policy := csp
	if dev {
		policy = devCSP
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", policy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		// same-origin keeps sign-in tokens in URLs from leaking to other
		// sites. Not no-referrer: that makes browsers send "Origin: null"
		// on form posts, which CrossOriginProtection rejects wherever
		// Sec-Fetch-Site isn't sent (plain http off localhost).
		h.Set("Referrer-Policy", "same-origin")
		// The microphone is this site's own: the Bridge layout listens for
		// the player's voice (docs/bridge.md). The browser still asks.
		h.Set("Permissions-Policy", "camera=(), microphone=(self), geolocation=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		if https {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		if !strings.HasPrefix(r.URL.Path, "/static/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// gameArt serves a game's default picture. It is drawn from the ID alone,
// so it needs no lookup and shows nothing about the game.
func gameArt(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSuffix(r.PathValue("id"), ".svg")
	if id == "" || len(id) > 64 || strings.Trim(id, "0123456789abcdefABCDEF-") != "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Write(gameart.SVG(id))
}

func cacheStatic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		next.ServeHTTP(w, r)
	})
}
