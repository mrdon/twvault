package web

import (
	"context"
	"errors"
	"net/http"

	"github.com/mrdon/twvault/archives/guides"
	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/apikeys"
	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/scriptai"
	"github.com/mrdon/twvault/twmp/internal/scripts"
	"github.com/mrdon/twvault/twmp/internal/users"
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
		s.newWriter = func(key, model string, used func(int)) assist.Writer { return scriptai.New(key, model, used) }
	}
	if s.newAnswerer == nil {
		// The guides' index is built once, here at startup.
		ix, err := guides.Default()
		if err != nil {
			log.Error("twmp: guide index; no Ask about the game", "err", err)
			return
		}
		s.newAnswerer = func(key, model string, used func(int)) assist.Answerer {
			return scriptai.NewAnswerer(key, model, ix, used)
		}
	}
}

func (s *Server) scriptRoutes(mux *http.ServeMux) {
	mux.Handle("GET /account/scripts", auth.RequireUser(http.HandlerFunc(s.scriptsPage)))
	mux.Handle("POST /account/scripts", auth.RequireUser(http.HandlerFunc(s.scriptAdd)))
	mux.Handle("GET /account/scripts/{id}", auth.RequireUser(http.HandlerFunc(s.scriptPage)))
	mux.Handle("GET /account/scripts/builtin/{name}", auth.RequireUser(http.HandlerFunc(s.builtinPage)))
	mux.Handle("POST /account/scripts/{id}/delete", auth.RequireUser(http.HandlerFunc(s.scriptDelete)))
	mux.Handle("POST /account/scripts/{id}/ask", auth.RequireUser(http.HandlerFunc(s.scriptAsk)))
	mux.Handle("POST /account/scripts/{id}/use", auth.RequireUser(http.HandlerFunc(s.scriptUse)))
	mux.Handle("POST /account/claude-key", auth.RequireUser(http.HandlerFunc(s.keySet)))
	mux.Handle("POST /account/claude-key/delete", auth.RequireUser(http.HandlerFunc(s.keyDelete)))
	mux.Handle("POST /account/claude-model", auth.RequireUser(http.HandlerFunc(s.modelSet)))
	mux.Handle("POST /account/question", auth.RequireUser(http.HandlerFunc(s.questionAsk)))
}

type scriptsData struct {
	Scripts []scripts.Row
	Source  string // a pasted script that didn't save, to fix
	Keys    bool   // keys can be stored (the server has a secret)
	Hint    string // the last 4 of the player's key, "" with none
	Models  []scriptai.ModelChoice
	Model   string // the chosen model's ID
	Builtin []*assist.Script
	API     string
	Whens   []string
	// Ask about the game: the question asked, and its answer.
	Question string
	Answer   *assist.GameAnswer
}

func (s *Server) scriptsPage(w http.ResponseWriter, r *http.Request) {
	s.showScripts(w, r, http.StatusOK, "", "")
}

func (s *Server) showScripts(w http.ResponseWriter, r *http.Request, status int, source, problem string) {
	s.showScriptsWith(w, r, status, scriptsData{Source: source}, problem)
}

// showScriptsWith is the scripts page with d's Source, Question and
// Answer.
func (s *Server) showScriptsWith(w http.ResponseWriter, r *http.Request, status int, d scriptsData, problem string) {
	if s.scripts == nil {
		http.NotFound(w, r)
		return
	}
	uid := auth.From(r.Context()).User.ID
	d.Keys, d.API, d.Whens, d.Builtin, d.Models = s.keys.Enabled(), assist.ScriptAPI, assist.Whens, assist.Bundled(), scriptai.Models
	var err error
	var model string
	if d.Scripts, err = s.scripts.List(r.Context(), uid); err == nil {
		d.Hint, err = s.keys.Hint(r.Context(), uid, apikeys.Anthropic)
	}
	if err == nil {
		model, err = s.keys.Model(r.Context(), uid, apikeys.Anthropic)
	}
	d.Model = chosenModel(model).ID
	if err != nil {
		log.Error("twmp: scripts page", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't load your scripts. Please try again.")
		return
	}
	s.render(w, r, status, "scripts", page{Title: "Helper scripts", Nav: "account", Error: problem, Data: d})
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

// modelSet stores which model drafts the player's scripts: only one
// scriptai offers, and only with a key.
func (s *Server) modelSet(w http.ResponseWriter, r *http.Request) {
	if s.scripts == nil {
		http.NotFound(w, r)
		return
	}
	id := r.PostFormValue("model")
	m, ok := scriptai.Choice(id)
	if !ok || id == "" {
		s.showScripts(w, r, http.StatusBadRequest, "", "Choose one of the models listed.")
		return
	}
	err := s.keys.SetModel(r.Context(), auth.From(r.Context()).User.ID, apikeys.Anthropic, m.ID)
	switch {
	case errors.Is(err, apikeys.ErrNoKey), errors.Is(err, apikeys.ErrNoSecret):
		s.showScripts(w, r, http.StatusBadRequest, "", "Set your Claude API key first.")
		return
	case err != nil:
		log.Error("twmp: set model", "err", err)
		s.showScripts(w, r, http.StatusInternalServerError, "", "Couldn't save it. Please try again.")
		return
	}
	http.Redirect(w, r, "/account/scripts?ok=model", http.StatusSeeOther)
}

// chosenModel is the stored choice if scriptai still offers it, else
// the default.
func chosenModel(id string) scriptai.ModelChoice {
	if m, ok := scriptai.Choice(id); ok {
		return m
	}
	m, _ := scriptai.Choice("")
	return m
}

// writerFor is the player's Ask, on their key with their chosen
// model and within the daily limits; nil with no key.
func (s *Server) writerFor(ctx context.Context, userID string) (assist.Writer, error) {
	key, err := s.keys.Get(ctx, userID, apikeys.Anthropic)
	if err != nil || key == "" || s.newWriter == nil {
		return nil, err
	}
	model, err := s.keys.Model(ctx, userID, apikeys.Anthropic)
	if err != nil {
		return nil, err
	}
	l := &limitedWriter{s: s, userID: userID}
	l.w = s.newWriter(key, chosenModel(model).ID, l.used)
	return l, nil
}

// answererFor is the player's Ask about the game, on their key and
// chosen model within the daily limits; nil with no key.
func (s *Server) answererFor(ctx context.Context, userID string) (assist.Answerer, error) {
	if s.newAnswerer == nil {
		return nil, nil
	}
	key, err := s.keys.Get(ctx, userID, apikeys.Anthropic)
	if err != nil || key == "" {
		return nil, err
	}
	model, err := s.keys.Model(ctx, userID, apikeys.Anthropic)
	if err != nil {
		return nil, err
	}
	l := &limitedAnswerer{s: s, userID: userID}
	l.a = s.newAnswerer(key, chosenModel(model).ID, l.used)
	return l, nil
}

// helperOptions is what the player's helper offers beyond its own
// errands: their stars, their scripts, and Ask only when they have a
// key.
func (s *Server) helperOptions(ctx context.Context, userID string) assist.Options {
	var o assist.Options
	if s.auth != nil && s.auth.Pool != nil {
		// On the account, as the layout is: every game, any computer.
		o.Stars = users.HelperStars{DB: s.auth.Pool, UserID: userID}
	}
	if s.scripts == nil {
		return o
	}
	o.Scripts = s.scripts.For(userID)
	var err error
	if o.Writer, err = s.writerFor(ctx, userID); err != nil {
		log.Error("twmp: read API key", "err", err)
	}
	if o.Writer != nil {
		if o.Answerer, err = s.answererFor(ctx, userID); err != nil {
			log.Error("twmp: read API key", "err", err)
		}
	}
	return o
}
