package web

// The Bridge layout's ears (docs/bridge.md, "Hearing"): each finished
// utterance is POSTed here and internal/bridge says what it was, on the
// player's own Claude key.
//
// What the browser sends (static/assist-bridge.js):
//
//	POST /account/bridge/hear
//	Content-Type: application/json
//	X-CSRF-Token: <the page's CSRF token: play.html's data-csrf, as
//	               assist-prefs.js sends it>
//	(same-origin fetch, so the session and twmp_csrf cookies go along
//	and Sec-Fetch-Site is same-origin; CrossOriginProtection refuses
//	anything cross-site)
//
//	{"text": "attack trader bob", "addressed": false,
//	 "mode": "idle" | "planning" | "running" | "prompt",
//	 "plan": "the draft's summary, when planning",
//	 "items": [{"id", "label", "detail"?, "more"?,
//	            "asks": [{"prompt", "choices"?, "labels"?, "default"?, "search"?}]}],
//	 "screen": ["the terminal's last lines"]}  // up to 8, for mode prompt
//
// It answers 200 with bridge.Heard:
//
//	{"kind": "quick"|"plan"|"change"|"approve"|"question"|"keys"|"ignore",
//	 "run": "item id", "answers": ["..."], "confirm": "...",  // quick only
//	 "keys": "y",                     // keys only (mode prompt): type these
//	 "say": "...", "why": "..."}
//
// "answers" is left out for a quick order whose item has no asks, and
// "run", "confirm" and "say" when empty. Every failure after the request
// is read (no key, a limit, a model error, a reply that doesn't check
// out) is a 200 "ignore" with a why. Only a body that isn't JSON (400),
// one over formLimit (413), no session (RequireUser) or a bad CSRF token
// (403) are not.

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/apikeys"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/bridge"
	"github.com/mrdon/twvault/twmp/internal/scriptai"
	"github.com/mrdon/twvault/twmp/internal/sitecfg"
)

// hearTimeout bounds one classification: the player is waiting to see
// their words acted on, and a late answer is thrown away by the layout.
const hearTimeout = 20 * time.Second

// hearOptions go to every Hearer; tests point them at a fake API.
var hearOptions []scriptai.Option

func (s *Server) bridgeRoutes(mux *http.ServeMux) {
	mux.Handle("POST /account/bridge/hear", auth.RequireUser(http.HandlerFunc(s.bridgeHear)))
	mux.Handle("GET /account/bridge/debug", auth.RequireUser(http.HandlerFunc(s.bridgeDebug)))
	mux.Handle("POST /account/bridge/log", auth.RequireUser(http.HandlerFunc(s.bridgeLog)))
}

// bridgeDebug tells the layout whether to send its events here
// (bridgeLog): only when the server logs at debug level, so a normal
// server never sees the chatter.
func (s *Server) bridgeDebug(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]bool{"debug": log.Enabled()})
}

// clientEvent is one thing the layout did: heard, typed, sent, a mode.
type clientEvent struct {
	At   int64           `json:"at"` // ms since the page loaded
	Kind string          `json:"kind"`
	Data json.RawMessage `json:"data,omitempty"`
}

// bridgeLog writes the layout's events into the server's log at debug
// level, beside the hearing they led to, so one log tells the story.
func (s *Server) bridgeLog(w http.ResponseWriter, r *http.Request) {
	if !log.Enabled() {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var events []clientEvent
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, formLimit)).Decode(&events); err != nil {
		http.Error(w, "Bad request.", http.StatusBadRequest)
		return
	}
	user := auth.From(r.Context()).User.ID
	for _, e := range events {
		log.Debug("twmp: bridge client", "user", user, "at", e.At, "kind", e.Kind, "data", string(e.Data))
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) bridgeHear(w http.ResponseWriter, r *http.Request) {
	var in bridge.Hearing
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, "Bad request.", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), hearTimeout)
	defer cancel()
	out := s.hear(ctx, auth.From(r.Context()).User.ID, in)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// hear classifies in on the player's key. Hearing counts toward the
// day's Claude tokens, as scripts and questions do, but not as an ask
// or a question: it runs on everything said while the mic is live.
func (s *Server) hear(ctx context.Context, userID string, in bridge.Hearing) bridge.Heard {
	if s.scripts == nil || !s.keys.Enabled() {
		return bridge.Ignore("the computer is offline here")
	}
	if _, bad := bridge.Clean(in); bad != "" {
		return bridge.Ignore(bad) // no key or limit lookups for nothing
	}
	key, err := s.keys.Get(ctx, userID, apikeys.Anthropic)
	if err != nil {
		log.Error("twmp: bridge read API key", "err", err)
		return bridge.Ignore("couldn't read your Claude key; try again")
	}
	if key == "" {
		return bridge.Ignore("set your Claude API key on your account page first")
	}
	if over, err := s.tokensUsedUp(ctx, userID); err != nil {
		log.Error("twmp: bridge check limit", "err", err)
		return bridge.Ignore("couldn't check today's limit; try again")
	} else if over {
		return bridge.Ignore("today's Claude limit is used up; it resets at midnight UTC")
	}
	tokens := 0
	used := func(n int) { tokens += n; s.addTokens(userID, n) }
	start := time.Now()
	out := bridge.New(key, used, hearOptions...).Hear(ctx, in)
	if log.Enabled() {
		log.Debug("twmp: bridge hear", "user", userID, "text", in.Text, "addressed", in.Addressed, "mode", in.Mode,
			"items", len(in.Items), "plan", in.Plan, "screen", in.Screen, "kind", out.Kind, "run", out.Run,
			"answers", out.Answers, "keys", out.Keys, "confirm", out.Confirm, "say", out.Say, "why", out.Why,
			"ms", time.Since(start).Milliseconds(), "tokens", tokens)
	}
	return out
}

// tokensUsedUp is whether the player's Claude use today has reached
// sitecfg's AskTokensPerDay (0: no limit).
func (s *Server) tokensUsedUp(ctx context.Context, userID string) (bool, error) {
	limit, err := s.site.Int(ctx, sitecfg.AskTokensPerDay)
	if err != nil || limit == 0 {
		return false, err
	}
	_, tokens, err := s.scripts.AskUse(ctx, userID)
	return err == nil && tokens >= limit, err
}
