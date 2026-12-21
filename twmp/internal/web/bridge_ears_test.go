package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func (b *browser) postEarsToken(csrf string) (int, string) {
	b.t.Helper()
	req, _ := http.NewRequest(http.MethodPost, b.base+"/account/bridge/ears-token", nil)
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	resp, err := b.c.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(out)
}

// The ears token is minted with the server's key, which never reaches
// the browser; with no key the feature is off (204), and a refusal
// upstream is a 502 that doesn't echo the key.
func TestBridgeEarsToken(t *testing.T) {
	var calls atomic.Int32
	var fail atomic.Bool
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/v1/single-use-token/realtime_scribe" {
			t.Errorf("request %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("xi-api-key") != "el-secret-key" {
			t.Errorf("not the server's key")
		}
		if fail.Load() {
			http.Error(w, `{"detail":"bad key el-secret-key"}`, http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, `{"token":"sutkn_abc"}`)
	}))
	defer api.Close()
	old := elevenLabsAPI
	elevenLabsAPI = api.URL
	t.Cleanup(func() { elevenLabsAPI = old })

	st := newSite(t)
	b := st.browser(t)
	if code, _ := b.postEarsToken(b.csrf()); code == http.StatusOK {
		t.Fatalf("signed out: %d", code)
	}
	st.signInByEmail(t, b, uniqueEmail(), uniqueHandle())
	if code, _ := b.postEarsToken(b.csrf()); code != http.StatusNoContent {
		t.Fatalf("no key: %d", code)
	}
	if calls.Load() != 0 {
		t.Fatal("called ElevenLabs with no key")
	}

	st.srv.cfg.ElevenLabsKey = "el-secret-key"
	if code, _ := b.postEarsToken(""); code != http.StatusForbidden {
		t.Fatalf("no csrf: %d", code)
	}
	code, body := b.postEarsToken(b.csrf())
	var tok earsToken
	if err := json.Unmarshal([]byte(body), &tok); err != nil || code != http.StatusOK ||
		tok.Token != "sutkn_abc" || !strings.HasPrefix(tok.URL, "wss://") {
		t.Fatalf("mint: %d %s", code, body)
	}
	if strings.Contains(body, "el-secret-key") {
		t.Fatal("key sent to the browser")
	}

	fail.Store(true)
	code, body = b.postEarsToken(b.csrf())
	if code != http.StatusBadGateway || strings.Contains(body, "el-secret-key") {
		t.Fatalf("refused: %d %s", code, body)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls %d", calls.Load())
	}
}
