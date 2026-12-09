package web

import (
	"context"
	"errors"
	"net/http"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/apikeys"
	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/scriptai"
	"github.com/mrdon/twvault/twmp/internal/scripts"
)

// The player's helper scripts: a page under their account to read,
// add (paste) and delete them, and to set the Claude API key the
// helper's Ask uses. Scripts are read-only here: the player can always
// see exactly what one does (docs/helper-scripts.md).

// SetScripts turns on players' scripts and, with keys enabled, their
// own Claude keys for drafting them.
func (s *Server) SetScripts(st *scripts.Store, keys *apikeys.Keys) {
	s.scripts, s.keys = st, keys
	if s.newWriter == nil {
		s.newWriter = func(key string) assist.Writer { return scriptai.New(key) }
	}
}

func (s *Server) scriptRoutes(mux *http.ServeMux) {
	mux.Handle("GET /account/scripts", auth.RequireUser(http.HandlerFunc(s.scriptsPage)))
	mux.Handle("POST /account/scripts", auth.RequireUser(http.HandlerFunc(s.scriptAdd)))
	mux.Handle("GET /account/scripts/{id}", auth.RequireUser(http.HandlerFunc(s.scriptPage)))
	mux.Handle("GET /account/scripts/builtin/{name}", auth.RequireUser(http.HandlerFunc(s.builtinPage)))
	mux.Handle("POST /account/scripts/{id}/delete", auth.RequireUser(http.HandlerFunc(s.scriptDelete)))
	mux.Handle("POST /account/claude-key", auth.RequireUser(http.HandlerFunc(s.keySet)))
	mux.Handle("POST /account/claude-key/delete", auth.RequireUser(http.HandlerFunc(s.keyDelete)))
}

type scriptsData struct {
	Scripts []scripts.Row
	Source  string // a pasted script that didn't save, to fix
	Keys    bool   // keys can be stored (the server has a secret)
	Hint    string // the last 4 of the player's key, "" with none
	Builtin []*assist.Script
	API     string
	Whens   []string
}

func (s *Server) scriptsPage(w http.ResponseWriter, r *http.Request) {
	s.showScripts(w, r, http.StatusOK, "", "")
}

func (s *Server) showScripts(w http.ResponseWriter, r *http.Request, status int, source, problem string) {
	if s.scripts == nil {
		http.NotFound(w, r)
		return
	}
	uid := auth.From(r.Context()).User.ID
	d := scriptsData{Source: source, Keys: s.keys.Enabled(), API: assist.ScriptAPI, Whens: assist.Whens,
		Builtin: assist.Bundled()}
	var err error
	if d.Scripts, err = s.scripts.List(r.Context(), uid); err == nil {
		d.Hint, err = s.keys.Hint(r.Context(), uid, apikeys.Anthropic)
	}
	if err != nil {
		log.Error("twmp: scripts page", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't load your scripts. Please try again.")
		return
	}
	s.render(w, r, status, "scripts", page{Title: "Helper scripts", Nav: "account", Error: problem, Data: d})
}

func (s *Server) scriptPage(w http.ResponseWriter, r *http.Request) {
	if s.scripts == nil || !validID(r.PathValue("id")) {
		http.NotFound(w, r)
		return
	}
	row, err := s.scripts.Get(r.Context(), auth.From(r.Context()).User.ID, r.PathValue("id"))
	if errors.Is(err, scripts.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Error("twmp: script page", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't load that script. Please try again.")
		return
	}
	s.render(w, r, http.StatusOK, "script", page{Title: row.Name, Nav: "account", Data: scriptView{Row: *row}})
}

// scriptView is a script's page: a player's, or one of the helper's own
// (Builtin, read-only and not deletable).
type scriptView struct {
	scripts.Row
	Builtin bool
}

// builtinPage shows one of the helper's own scripts.
func (s *Server) builtinPage(w http.ResponseWriter, r *http.Request) {
	sc := assist.BundledScript(r.PathValue("name"))
	if s.scripts == nil || sc == nil {
		http.NotFound(w, r)
		return
	}
	v := scriptView{Row: scripts.Row{Name: sc.Name, Description: sc.Description, When: sc.When, Source: sc.Source}, Builtin: true}
	s.render(w, r, http.StatusOK, "script", page{Title: sc.Name, Nav: "account", Data: v})
}

func (s *Server) scriptAdd(w http.ResponseWriter, r *http.Request) {
	if s.scripts == nil {
		http.NotFound(w, r)
		return
	}
	src := r.PostFormValue("source") // limitBody caps the form
	_, err := s.scripts.Create(r.Context(), auth.From(r.Context()).User.ID, src, scripts.OriginPlayer)
	if err != nil {
		if !errors.Is(err, scripts.ErrTooMany) {
			if _, perr := assist.ParseScript(src); perr == nil {
				log.Error("twmp: save script", "err", err)
				err = errors.New("Couldn't save it. Please try again.")
			}
		}
		if len(src) > assist.MaxScriptSource {
			src = "" // too long to keep: not echoed back
		}
		s.showScripts(w, r, http.StatusBadRequest, src, err.Error())
		return
	}
	http.Redirect(w, r, "/account/scripts?ok=script", http.StatusSeeOther)
}

func (s *Server) scriptDelete(w http.ResponseWriter, r *http.Request) {
	if s.scripts == nil || !validID(r.PathValue("id")) {
		http.NotFound(w, r)
		return
	}
	err := s.scripts.Delete(r.Context(), auth.From(r.Context()).User.ID, r.PathValue("id"))
	if err != nil && !errors.Is(err, scripts.ErrNotFound) {
		log.Error("twmp: delete script", "err", err)
	}
	http.Redirect(w, r, "/account/scripts?ok=scriptgone", http.StatusSeeOther)
}

func (s *Server) keySet(w http.ResponseWriter, r *http.Request) {
	if s.scripts == nil {
		http.NotFound(w, r)
		return
	}
	err := s.keys.Set(r.Context(), auth.From(r.Context()).User.ID, apikeys.Anthropic, r.PostFormValue("key"))
	switch {
	case errors.Is(err, apikeys.ErrBadKey), errors.Is(err, apikeys.ErrNoSecret):
		s.showScripts(w, r, http.StatusBadRequest, "", err.Error()+".")
		return
	case err != nil:
		log.Error("twmp: set API key", "err", err) // never the key itself
		s.showScripts(w, r, http.StatusInternalServerError, "", "Couldn't save the key. Please try again.")
		return
	}
	http.Redirect(w, r, "/account/scripts?ok=key", http.StatusSeeOther)
}

func (s *Server) keyDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.keys.Delete(r.Context(), auth.From(r.Context()).User.ID, apikeys.Anthropic); err != nil {
		log.Error("twmp: remove API key", "err", err)
	}
	http.Redirect(w, r, "/account/scripts?ok=keygone", http.StatusSeeOther)
}

// helperOptions is what the player's helper offers beyond its own
// errands: their scripts, and Ask only when they have a key.
func (s *Server) helperOptions(ctx context.Context, userID string) assist.Options {
	var o assist.Options
	if s.scripts == nil {
		return o
	}
	o.Scripts = s.scripts.For(userID)
	key, err := s.keys.Get(ctx, userID, apikeys.Anthropic)
	if err != nil {
		log.Error("twmp: read API key", "err", err)
	}
	if key != "" && s.newWriter != nil {
		o.Writer = s.newWriter(key)
	}
	return o
}
