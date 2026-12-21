package web

// Bridge's answerer (docs/bridge.md): a question the classifier sorted
// is POSTed here with the session's history, and internal/bridge
// answers it or hands it back for Kelvin's own answerer.
//
//	POST /account/bridge/answer   (same headers as /account/bridge/hear)
//	{"question": "why didn't you explore?", "log": ["..."], "state": "..."}
//
// It answers 200 with bridge.Reply: {"answer": "..."} or {"defer": true}.
// A problem (no key, a limit) is an answer saying so.

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/apikeys"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/bridge"
)

func (s *Server) bridgeAnswer(w http.ResponseWriter, r *http.Request) {
	var in bridge.Asking
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, formLimit)).Decode(&in); err != nil {
		http.Error(w, "Bad request.", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), hearTimeout)
	defer cancel()
	userID := auth.From(r.Context()).User.ID
	var out bridge.Reply
	if hr, tokens, why := s.hearerFor(ctx, userID); hr == nil {
		out = bridge.Reply{Answer: why}
	} else {
		start := time.Now()
		out = hr.Answer(ctx, in)
		log.Debug("twmp: bridge answer", "user", userID, "question", in.Question, "log", len(in.Log),
			"defer", out.Defer, "answer", out.Answer, "ms", time.Since(start).Milliseconds(), "tokens", *tokens)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// hearerFor is a Hearer on the player's key that counts its tokens
// toward the day's Claude limit, as scripts and questions do; nil and
// why not when there's no key or the limit is reached.
func (s *Server) hearerFor(ctx context.Context, userID string) (*bridge.Hearer, *int, string) {
	if s.scripts == nil || !s.keys.Enabled() {
		return nil, nil, "the computer is offline here"
	}
	key, err := s.keys.Get(ctx, userID, apikeys.Anthropic)
	if err != nil {
		log.Error("twmp: bridge read API key", "err", err)
		return nil, nil, "couldn't read your Claude key; try again"
	}
	if key == "" {
		return nil, nil, "set your Claude API key on your account page first"
	}
	if over, err := s.tokensUsedUp(ctx, userID); err != nil {
		log.Error("twmp: bridge check limit", "err", err)
		return nil, nil, "couldn't check today's limit; try again"
	} else if over {
		return nil, nil, "today's Claude limit is used up; it resets at midnight UTC"
	}
	tokens := new(int)
	used := func(n int) { *tokens += n; s.addTokens(userID, n) }
	return bridge.New(key, used, hearOptions...), tokens, ""
}
