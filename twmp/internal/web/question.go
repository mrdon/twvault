package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/scriptai"
	"github.com/mrdon/twvault/twmp/internal/scripts"
)

// Ask about the game on the scripts page, as in the helper: the
// player's question, answered from the guides on their key, within the
// same daily limits. Nothing is kept.

const questionTimeout = 2 * time.Minute

func (s *Server) questionAsk(w http.ResponseWriter, r *http.Request) {
	if s.scripts == nil {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	q := strings.TrimSpace(r.PostFormValue("q"))
	d := scriptsData{Question: q}
	switch {
	case q == "":
		s.showScriptsWith(w, r, http.StatusBadRequest, d, "What do you want to know?")
		return
	case len(q) > scriptai.MaxQuestion:
		s.showScriptsWith(w, r, http.StatusBadRequest, d, fmt.Sprintf("Keep it under %d characters.", scriptai.MaxQuestion))
		return
	}
	a, err := s.answererFor(ctx, auth.From(ctx).User.ID)
	if err != nil {
		log.Error("twmp: question", "err", err)
		s.showScriptsWith(w, r, http.StatusInternalServerError, d, "Couldn't ask. Please try again.")
		return
	}
	if a == nil {
		s.showScriptsWith(w, r, http.StatusBadRequest, d, "Set your Claude API key first.")
		return
	}
	actx, cancel := context.WithTimeout(ctx, questionTimeout)
	defer cancel()
	ans, err := a.Answer(actx, q, nil) // no game here: no trader tools
	switch {
	case errors.Is(err, scriptai.ErrNotGame):
		s.showScriptsWith(w, r, http.StatusBadRequest, d, "Ask about the game only answers questions about playing 1.03d.")
		return
	case errors.Is(err, scripts.ErrQuestionLimit):
		s.showScriptsWith(w, r, http.StatusTooManyRequests, d, "Today's question limit is used up; it resets at midnight UTC.")
		return
	case err != nil:
		s.showScriptsWith(w, r, http.StatusBadGateway, d, "No answer: "+err.Error()+".")
		return
	}
	d.Answer = &ans
	s.showScriptsWith(w, r, http.StatusOK, d, "")
}
