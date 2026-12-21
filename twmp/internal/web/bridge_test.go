package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/bridge"
	"github.com/mrdon/twvault/twmp/internal/scriptai"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// postHear POSTs as assist-bridge.js does: JSON, the CSRF token in its
// header (csrf "" sends none). It returns the status and the body.
func (b *browser) postHear(body, csrf string) (int, string) {
	b.t.Helper()
	req, _ := http.NewRequest(http.MethodPost, b.base+"/account/bridge/hear", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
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

func heard(t *testing.T, body string) bridge.Heard {
	t.Helper()
	var h bridge.Heard
	if err := json.Unmarshal([]byte(body), &h); err != nil {
		t.Fatalf("reply %q: %v", body, err)
	}
	return h
}

const hearBody = `{"text":"attack trader bob","addressed":false,"mode":"idle",
	"items":[{"id":"attack","label":"Attack","asks":[{"prompt":"Whom?","choices":["Bob","Ann"]}]}]}`

// The player's words go to the classifier on their key and come back
// checked; with no key, or a reply naming an order that isn't there,
// it is a 200 ignore. Without a session or the CSRF token it is refused.
func TestBridgeHear(t *testing.T) {
	var calls atomic.Int32
	reply := `{"kind":"quick","run":"attack","answers":["bob"],"why":"one order"}`
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if !strings.HasSuffix(r.Header.Get("Authorization"), "Q9zZ") {
			t.Errorf("not the player's key")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"type":"message","role":"assistant","content":[{"type":"tool_use","id":"t","name":"heard","input":`+
			reply+`}],"stop_reason":"tool_use","usage":{"input_tokens":10,"output_tokens":5}}`)
	}))
	defer api.Close()
	hearOptions = []scriptai.Option{scriptai.WithBaseURL(api.URL)}
	t.Cleanup(func() { hearOptions = nil })

	st := newSite(t)
	b := st.browser(t)
	email := uniqueEmail()
	if code, _ := b.postHear(hearBody, b.csrf()); code == http.StatusOK {
		t.Fatalf("signed out: %d", code)
	}
	st.signInByEmail(t, b, email, uniqueHandle())
	if code, _ := b.postHear(hearBody, ""); code != http.StatusForbidden {
		t.Fatalf("no csrf: %d", code)
	}
	if code, _ := b.postHear(`{"text":`, b.csrf()); code != http.StatusBadRequest {
		t.Fatalf("bad json: %d", code)
	}
	code, body := b.postHear(hearBody, b.csrf())
	if h := heard(t, body); code != http.StatusOK || h.Kind != bridge.KindIgnore || !strings.Contains(h.Why, "key") {
		t.Fatalf("no key: %d %s", code, body)
	}
	if calls.Load() != 0 {
		t.Fatal("called Claude with no key")
	}

	b.post("/account/claude-key", url.Values{"key": {"sk-ant-api03-" + strings.Repeat("k", 40) + "Q9zZ"}})
	code, body = b.postHear(hearBody, b.csrf())
	if h := heard(t, body); code != http.StatusOK || h.Kind != bridge.KindQuick || h.Run != "attack" ||
		len(h.Answers) != 1 || h.Answers[0] != "Bob" || h.Confirm != "" {
		t.Fatalf("quick: %d %s", code, body)
	}

	reply = `{"kind":"quick","run":"selfdestruct","why":"w"}`
	code, body = b.postHear(hearBody, b.csrf())
	// Not dropped: drafted as a plan of the words, for approval.
	if h := heard(t, body); code != http.StatusOK || h.Kind != bridge.KindPlan || h.Run != "" || h.Goal == "" {
		t.Fatalf("run not offered: %d %s", code, body)
	}
	if code, body := b.postHear(`{"text":"`+strings.Repeat("a", bridge.MaxText+1)+`"}`, b.csrf()); code != http.StatusOK ||
		heard(t, body).Kind != bridge.KindIgnore {
		t.Fatalf("too long: %d %s", code, body)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls %d", calls.Load())
	}
	u, err := users.ByEmail(t.Context(), st.svc.Pool, email)
	if err != nil {
		t.Fatal(err)
	}
	if _, tokens, err := st.srv.scripts.AskUse(t.Context(), u.ID); err != nil || tokens != 30 {
		t.Fatalf("tokens %d %v", tokens, err)
	}
}
