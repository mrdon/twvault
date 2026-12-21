package web

// The Bridge voice's cloud ears (static/bridge-voice-cloud.js): the
// browser streams the mic straight to ElevenLabs' realtime
// speech-to-text (Scribe v2 Realtime), on a single-use token minted
// here with the server's ELEVENLABS_API_KEY. The key never leaves the
// server; a token is good for one session and expires unused after 15
// minutes.
//
//	POST /account/bridge/ears-token   (X-CSRF-Token, same-origin)
//
// 200 {"token": "...", "url": "wss://..."} when the key is set and the
// mint worked; 204 when the feature is off (no key), so the voice goes
// on to the local recognizer; 502 when ElevenLabs refused.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/auth"
)

// elevenLabsAPI and elevenLabsWS are ElevenLabs' hosts; tests point the
// API at a fake. The WebSocket host is in the CSP (server.go).
var (
	elevenLabsAPI = "https://api.elevenlabs.io"
	elevenLabsWS  = "wss://api.elevenlabs.io/v1/speech-to-text/realtime"
)

// earsSessionSecs closes a realtime session after an hour; the voice
// mints a new token and reconnects when one ends.
const earsSessionSecs = 3600

type earsToken struct {
	Token string `json:"token"`
	URL   string `json:"url"`
}

func (s *Server) bridgeEarsToken(w http.ResponseWriter, r *http.Request) {
	if s.cfg.ElevenLabsKey == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	start := time.Now()
	tok, err := mintEarsToken(ctx, s.cfg.ElevenLabsKey)
	user := auth.From(r.Context()).User.ID
	if err != nil {
		log.Warn("twmp: bridge ears token", "user", user, "err", err)
		http.Error(w, "The speech service is unavailable.", http.StatusBadGateway)
		return
	}
	log.Debug("twmp: bridge ears token minted", "user", user, "ms", time.Since(start).Milliseconds())
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(earsToken{Token: tok, URL: elevenLabsWS})
}

// mintEarsToken asks ElevenLabs for a single-use realtime_scribe token.
// Errors carry the status, never the key.
func mintEarsToken(ctx context.Context, key string) (string, error) {
	url := fmt.Sprintf("%s/v1/single-use-token/realtime_scribe?max_session_duration_seconds=%d", elevenLabsAPI, earsSessionSecs)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	if err != nil {
		return "", fmt.Errorf("building token request: %w", err)
	}
	req.Header.Set("xi-api-key", key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("minting token: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("minting token: status %d", resp.StatusCode)
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.Token == "" {
		return "", fmt.Errorf("minting token: unreadable reply")
	}
	return out.Token, nil
}
