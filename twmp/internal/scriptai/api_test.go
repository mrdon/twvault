package scriptai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// The request body is the Messages API's: the system blocks with the
// cache mark on the cached one, tools with their input_schema, and
// tool_choice none, byte for byte (the SDK sent the same).
func TestRequestBody(t *testing.T) {
	m, _ := Choice("claude-opus-5-5")
	p := m.params([]textBlock{newText("rules"), {Text: "facts", Type: "text", CacheControl: ephemeral}},
		[]message{userText("q")})
	p.Tools = helpTools[1:]
	p.OutputConfig = &outputConfig{Effort: "medium"}
	p.ToolChoice = &toolChoice{Type: "none"}
	got, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"cache_control":{"type":"ephemeral"},"max_tokens":16000,` +
		`"messages":[{"role":"user","content":[{"text":"q","type":"text"}]}],` +
		`"model":"claude-opus-5-5","fallbacks":"default","output_config":{"effort":"medium"},` +
		`"system":[{"text":"rules","type":"text"},{"text":"facts","type":"text","cache_control":{"type":"ephemeral"}}],` +
		`"tool_choice":{"type":"none"},` +
		`"tools":[{"input_schema":{"properties":{"guide":{"description":"Guide ID, e.g. \"iago\".","type":"string"},` +
		`"section":{"description":"Section ID, e.g. \"IAGO-125\".","type":"string"}},"required":["guide","section"],"type":"object"},` +
		`"name":"read_section","description":"Read one guide section in full, by the guide and section IDs search_guides returned."}]}`
	if string(got) != want {
		t.Fatalf("body\n got %s\nwant %s", got, want)
	}
	if len(p.betas) != 1 || p.betas[0] != fallbackBeta {
		t.Fatalf("betas %v", p.betas)
	}
	// Haiku has no fallbacks: neither the field nor the beta.
	h, _ := Choice("claude-haiku-5-5")
	if b, _ := json.Marshal(h.params(nil, nil)); strings.Contains(string(b), "fallbacks") || h.params(nil, nil).betas != nil {
		t.Fatalf("haiku %s", b)
	}
}

// A reply's blocks go back whole in the assistant turn, thinking (and
// its signature) and blocks this code doesn't know included, less
// null fields; the tool's result follows in one user message. The
// headers are the API's, the key only in Authorization.
func TestToolRoundTrip(t *testing.T) {
	var mu sync.Mutex
	var bodies [][]byte
	var hdrs []http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		n := len(bodies)
		bodies, hdrs = append(bodies, b), append(hdrs, r.Header.Clone())
		mu.Unlock()
		if r.Method != http.MethodPost || r.URL.Path != "/v1/messages" {
			t.Errorf("%s %s", r.Method, r.URL)
		}
		w.Header().Set("Content-Type", "application/json")
		if n == 0 {
			_, _ = io.WriteString(w, `{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-5-5",
				"content":[{"type":"thinking","thinking":"","signature":"c2ln"},
					{"type":"fallback","from":{"model":"a"},"to":{"model":"b"}},
					{"type":"text","text":"Looking.","citations":null},
					{"type":"tool_use","id":"toolu_1","name":"search_guides","input":{"query":"rob port"}}],
				"stop_reason":"tool_use","usage":{"input_tokens":5,"output_tokens":7,"cache_read_input_tokens":3,"cache_creation_input_tokens":2}}`)
			return
		}
		_, _ = io.WriteString(w, `{"type":"message","role":"assistant","content":[{"type":"text","text":"Rob at -100.\nSources: none"}],
			"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`)
	}))
	t.Cleanup(srv.Close)
	used := 0
	ans, err := answerer(t, srv, &used).Answer(context.Background(), "How do I rob?", nil)
	if err != nil || len(ans.Lines) != 1 || ans.Lines[0] != "Rob at -100." {
		t.Fatalf("%+v %v", ans, err)
	}
	if len(bodies) != 2 || used != 14+2 {
		t.Fatalf("%d requests, %d tokens", len(bodies), used)
	}
	var second struct{ Messages []json.RawMessage }
	if err := json.Unmarshal(bodies[1], &second); err != nil || len(second.Messages) != 3 {
		t.Fatalf("%s", bodies[1])
	}
	wantAsst := `{"role":"assistant","content":[{"signature":"c2ln","thinking":"","type":"thinking"},` +
		`{"from":{"model":"a"},"to":{"model":"b"},"type":"fallback"},{"text":"Looking.","type":"text"},` +
		`{"id":"toolu_1","input":{"query":"rob port"},"name":"search_guides","type":"tool_use"}]}`
	if string(second.Messages[1]) != wantAsst {
		t.Fatalf("assistant turn\n got %s\nwant %s", second.Messages[1], wantAsst)
	}
	var result struct {
		Role    string
		Content []struct {
			Type    string `json:"type"`
			ID      string `json:"tool_use_id"`
			IsError *bool  `json:"is_error"`
			Content []textBlock
		}
	}
	if err := json.Unmarshal(second.Messages[2], &result); err != nil || result.Role != "user" || len(result.Content) != 1 {
		t.Fatalf("%s", second.Messages[2])
	}
	r := result.Content[0]
	if r.Type != "tool_result" || r.ID != "toolu_1" || r.IsError == nil || *r.IsError ||
		len(r.Content) != 1 || !strings.Contains(r.Content[0].Text, "<search_results>") {
		t.Fatalf("tool result %s", second.Messages[2])
	}
	h := hdrs[0]
	if h.Get("Authorization") != "Bearer sk-ant-test" || h.Get("Anthropic-Version") != apiVersion ||
		h.Get("Anthropic-Beta") != fallbackBeta || h.Get("Content-Type") != "application/json" || h.Get("X-Api-Key") != "" {
		t.Fatalf("headers %v", h)
	}
}

// Errors are the API's type and message, mapped to the player's words;
// the key is in neither. Rate limits and overloads are tried twice more.
func TestAPIErrors(t *testing.T) {
	for _, tc := range []struct {
		status        int
		typ, want     string
		wantRequests  int
		retryAfterSec string
	}{
		{401, "authentication_error", "Claude refused the API key; check it on your account page", 1, ""},
		{429, "rate_limit_error", "Claude is rate limiting your key; try again in a minute", 3, "0.01"},
		{529, "overloaded_error", "Claude is unavailable; try again later", 3, "0.01"},
		{400, "invalid_request_error", "Claude rejected the request: nope", 1, ""},
	} {
		n := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n++
			if tc.retryAfterSec != "" {
				w.Header().Set("Retry-After", tc.retryAfterSec)
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(tc.status)
			_, _ = io.WriteString(w, `{"type":"error","error":{"type":"`+tc.typ+`","message":"nope"}}`)
		}))
		c := newClient("sk-ant-secret", []Option{WithBaseURL(srv.URL)})
		_, err := c.create(context.Background(), &request{Model: "m", MaxTokens: 1})
		var apierr *APIError
		if !errors.As(err, &apierr) || apierr.StatusCode != tc.status || apierr.Type != tc.typ || apierr.Message != "nope" {
			t.Errorf("%d: %v", tc.status, err)
		}
		if strings.Contains(err.Error(), "secret") || n != tc.wantRequests {
			t.Errorf("%d: %v after %d requests", tc.status, err, n)
		}
		if got := apiError(err).Error(); got != tc.want {
			t.Errorf("%d: %q", tc.status, got)
		}
		srv.Close()
	}
}

// A cancelled call stops at once, and isn't retried.
func TestAPICancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body) // so the server notices the client hang up
		cancel()
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	_, err := newClient("k", []Option{WithBaseURL(srv.URL)}).create(ctx, &request{Model: "m", MaxTokens: 1})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("%v", err)
	}
}

// Retries back off from half a second, doubling to maxBackoff, less up
// to a quarter at random; a wait the server asked for is kept.
func TestBackoff(t *testing.T) {
	for attempt, base := range []time.Duration{500 * time.Millisecond, time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 8 * time.Second} {
		for range 20 {
			if d := backoff(attempt, 0); d > base || d < base*3/4 {
				t.Fatalf("attempt %d: %v", attempt, d)
			}
		}
	}
	if d := backoff(0, 3*time.Second); d != 3*time.Second {
		t.Fatalf("asked: %v", d)
	}
	h := http.Header{}
	h.Set("Retry-After", "120")
	if retryAfter(h) != 0 {
		t.Fatal("long Retry-After kept")
	}
	h.Set("Retry-After-Ms", "250")
	if retryAfter(h) != 250*time.Millisecond {
		t.Fatal("Retry-After-Ms")
	}
}
