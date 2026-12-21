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
)

// postAnswer POSTs a question as bridge-session.js does.
func (b *browser) postAnswer(body, csrf string) (int, bridge.Reply) {
	b.t.Helper()
	req, _ := http.NewRequest(http.MethodPost, b.base+"/account/bridge/answer", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	resp, err := b.c.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	var r bridge.Reply
	if resp.StatusCode == http.StatusOK {
		out, _ := io.ReadAll(resp.Body)
		if err := json.Unmarshal(out, &r); err != nil {
			b.t.Fatalf("reply %q: %v", out, err)
		}
	}
	return resp.StatusCode, r
}

// A question about the session is answered on the player's key, with
// the log as data; a game question is handed back. With no key it is
// an answer saying so; without the CSRF token it is refused.
func TestBridgeAnswer(t *testing.T) {
	var calls atomic.Int32
	reply := `{"defer":false,"answer":"Sector 67 looked occupied, so I held."}`
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if b, _ := io.ReadAll(r.Body); !strings.Contains(string(b), "density 140") {
			t.Errorf("log not sent: %s", b)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"type":"message","role":"assistant","content":[{"type":"tool_use","id":"t","name":"reply","input":`+
			reply+`}],"stop_reason":"tool_use","usage":{"input_tokens":10,"output_tokens":5}}`)
	}))
	defer api.Close()
	hearOptions = []scriptai.Option{scriptai.WithBaseURL(api.URL)}
	t.Cleanup(func() { hearOptions = nil })

	const body = `{"question":"why did it stop","log":["Failed: sector 67 density 140, 100 expected"],"state":"sector 12"}`
	st := newSite(t)
	b := st.browser(t)
	st.signInByEmail(t, b, uniqueEmail(), uniqueHandle())
	if code, _ := b.postAnswer(body, ""); code != http.StatusForbidden {
		t.Fatalf("no csrf: %d", code)
	}
	if code, _ := b.postAnswer(`{"question":`, b.csrf()); code != http.StatusBadRequest {
		t.Fatalf("bad json: %d", code)
	}
	if code, r := b.postAnswer(body, b.csrf()); code != http.StatusOK || r.Defer || !strings.Contains(r.Answer, "key") {
		t.Fatalf("no key: %d %+v", code, r)
	}
	if calls.Load() != 0 {
		t.Fatal("called Claude with no key")
	}

	b.post("/account/claude-key", url.Values{"key": {"sk-ant-api03-" + strings.Repeat("k", 40) + "Q9zZ"}})
	if code, r := b.postAnswer(body, b.csrf()); code != http.StatusOK || r.Answer != "Sector 67 looked occupied, so I held." {
		t.Fatalf("answer: %d %+v", code, r)
	}
	reply = `{"defer":true}`
	if code, r := b.postAnswer(body, b.csrf()); code != http.StatusOK || !r.Defer || r.Answer != "" {
		t.Fatalf("defer: %d %+v", code, r)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls %d", calls.Load())
	}
}
