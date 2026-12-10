package web

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/apikeys"
	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/scriptai"
	"github.com/mrdon/twvault/twmp/internal/scripts"
)

// A script's conversation with Claude, on its page: the player asks for
// a change, Claude's new version is shown in full, and saving it
// replaces the source (the previous version stays in the conversation,
// docs/helper-scripts.md).

const (
	maxScriptAsk = scriptai.MaxAsk
	writeTimeout = 3 * time.Minute
)

// scriptView is a script's page: a player's, or one of the helper's own
// (Builtin, read-only and not deletable).
type scriptView struct {
	scripts.Row
	Builtin  bool
	History  []historyRow
	Proposal *assist.Exchange // a version from the conversation, to read and save
	Hash     string           // the proposal's
	CanAsk   bool             // the player has a Claude key
	Ask      string           // an ask that failed, to try again
}

// historyRow is one exchange, compactly: what was asked, and whether
// its version is the script now.
type historyRow struct {
	N       int
	Ask     string
	Reply   string // what Claude said with that version
	Hash    string
	Current bool
}

func sourceHash(src string) string {
	sum := sha256.Sum256([]byte(src))
	return hex.EncodeToString(sum[:])
}

func (s *Server) scriptPage(w http.ResponseWriter, r *http.Request) {
	s.showScript(w, r, http.StatusOK, "", "")
}

func (s *Server) showScript(w http.ResponseWriter, r *http.Request, status int, ask, problem string) {
	if s.scripts == nil || !validID(r.PathValue("id")) {
		http.NotFound(w, r)
		return
	}
	uid := auth.From(r.Context()).User.ID
	row, err := s.scripts.Get(r.Context(), uid, r.PathValue("id"))
	if errors.Is(err, scripts.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	var session []assist.Exchange
	var hint string
	if err == nil {
		session, err = s.scripts.Session(r.Context(), uid, row.ID)
	}
	if err == nil {
		hint, err = s.keys.Hint(r.Context(), uid, apikeys.Anthropic)
	}
	if err != nil {
		log.Error("twmp: script page", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't load that script. Please try again.")
		return
	}
	v := scriptView{Row: *row, CanAsk: hint != "" && s.keys.Enabled(), Ask: ask}
	want := r.URL.Query().Get("v")
	for i, ex := range session {
		h := sourceHash(ex.Source)
		v.History = append(v.History, historyRow{N: i + 1, Ask: ex.Ask, Reply: ex.Reply, Hash: h, Current: ex.Source == row.Source})
		if h == want && ex.Source != row.Source {
			v.Proposal, v.Hash = &session[i], h
		}
	}
	s.render(w, r, status, "script", page{Title: row.Name, Nav: "account", Error: problem, Data: v})
}

// scriptAsk has Claude change a script, with its conversation, and
// shows the new version; nothing changes until the player saves it.
func (s *Server) scriptAsk(w http.ResponseWriter, r *http.Request) {
	if s.scripts == nil || !validID(r.PathValue("id")) {
		http.NotFound(w, r)
		return
	}
	ctx, uid, id := r.Context(), auth.From(r.Context()).User.ID, r.PathValue("id")
	ask := strings.TrimSpace(r.PostFormValue("ask"))
	switch {
	case ask == "":
		s.showScript(w, r, http.StatusBadRequest, ask, "What should change?")
		return
	case len(ask) > maxScriptAsk:
		s.showScript(w, r, http.StatusBadRequest, "", fmt.Sprintf("Keep it under %d characters.", maxScriptAsk))
		return
	}
	row, err := s.scripts.Get(ctx, uid, id)
	if errors.Is(err, scripts.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	var session []assist.Exchange
	var writer assist.Writer
	if err == nil {
		session, err = s.scripts.Session(ctx, uid, id)
	}
	if err == nil {
		writer, err = s.writerFor(ctx, uid)
	}
	if err != nil {
		log.Error("twmp: script ask", "err", err)
		s.showScript(w, r, http.StatusInternalServerError, ask, "Couldn't ask. Please try again.")
		return
	}
	if writer == nil {
		s.showScript(w, r, http.StatusBadRequest, ask, "Set your Claude API key on the scripts page first.")
		return
	}
	history := assist.WithCurrent(session, row.Source)
	wctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	ex, err := writer.Write(wctx, history, ask, nil) // no game here
	switch {
	case errors.Is(err, scriptai.ErrNotScript):
		s.showScript(w, r, http.StatusBadRequest, ask, "Ask only writes scripts.")
		return
	case errors.Is(err, scripts.ErrAskLimit):
		s.showScript(w, r, http.StatusTooManyRequests, ask, "Today's Ask limit is used up; it resets at midnight UTC.")
		return
	case err != nil:
		s.showScript(w, r, http.StatusBadGateway, ask, "No script: "+err.Error()+".")
		return
	}
	if err := s.scripts.SetSession(ctx, uid, id, append(history, ex)); err != nil {
		log.Error("twmp: keep script session", "err", err)
		s.showScript(w, r, http.StatusInternalServerError, ask, "Couldn't keep it. Please try again.")
		return
	}
	http.Redirect(w, r, "/account/scripts/"+id+"?v="+sourceHash(ex.Source)+"#proposal", http.StatusSeeOther)
}

// scriptUse saves a version from the script's conversation as its
// source. Only a version the conversation holds can be saved.
func (s *Server) scriptUse(w http.ResponseWriter, r *http.Request) {
	if s.scripts == nil || !validID(r.PathValue("id")) {
		http.NotFound(w, r)
		return
	}
	ctx, uid, id := r.Context(), auth.From(r.Context()).User.ID, r.PathValue("id")
	session, err := s.scripts.Session(ctx, uid, id)
	if errors.Is(err, scripts.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Error("twmp: script use", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't save it. Please try again.")
		return
	}
	v := r.PostFormValue("v")
	for _, ex := range session {
		if sourceHash(ex.Source) != v {
			continue
		}
		if err := s.scripts.Replace(ctx, uid, id, ex.Source, session); err != nil {
			log.Error("twmp: script use", "err", err)
			s.errorPage(w, r, http.StatusInternalServerError, "Couldn't save it. Please try again.")
			return
		}
		http.Redirect(w, r, "/account/scripts/"+id+"?ok=script", http.StatusSeeOther)
		return
	}
	s.showScript(w, r, http.StatusBadRequest, "", "That version is no longer in the script's history.")
}
