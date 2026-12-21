package bridge

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/scriptai"
)

// fakeAPI answers every Messages call with reply as the heard tool's
// input (status 200), or with status and no reply; got is the last
// request body.
func fakeAPI(t *testing.T, status int, reply string, got *map[string]any) *httptest.Server {
	return fakeTool(t, "heard", status, reply, got)
}

// fakeTool is fakeAPI answering as the named tool.
func fakeTool(t *testing.T, name string, status int, reply string, got *map[string]any) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if got != nil {
			_ = json.Unmarshal(b, got)
		}
		w.Header().Set("Content-Type", "application/json")
		if status != http.StatusOK {
			w.Header().Set("X-Should-Retry", "false")
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `{"type":"error","error":{"type":"authentication_error","message":"bad key"}}`)
			return
		}
		_, _ = io.WriteString(w, `{"type":"message","role":"assistant","content":[{"type":"tool_use","id":"toolu_1","name":"`+name+`","input":`+
			reply+`}],"stop_reason":"tool_use","usage":{"input_tokens":10,"output_tokens":5}}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// Hear sends Haiku a forced heard call with the screen as data, and
// checks what comes back; the tokens are counted.
func TestHear(t *testing.T) {
	var req map[string]any
	srv := fakeAPI(t, http.StatusOK, `{"kind":"quick","run":"move","answers":["123"],"why":"one order"}`, &req)
	tokens := 0
	got := New("sk-test", func(n int) { tokens += n }, scriptai.WithBaseURL(srv.URL)).Hear(context.Background(), screen(ModeIdle))
	if got.Kind != KindQuick || got.Run != "move" || len(got.Answers) != 1 || got.Answers[0] != "123" {
		t.Fatalf("heard %+v", got)
	}
	if tokens != 15 {
		t.Fatalf("tokens %d", tokens)
	}
	if req["model"] != Model {
		t.Fatalf("model %v", req["model"])
	}
	if tc, _ := json.Marshal(req["tool_choice"]); string(tc) != `{"name":"heard","type":"tool"}` {
		t.Fatalf("tool_choice %s", tc)
	}
	msg, _ := json.Marshal(req["messages"])
	if !strings.Contains(string(msg), "move to sector 123") || !strings.Contains(string(msg), `\"id\":\"haggle\"`) {
		t.Fatalf("message %s", msg)
	}
}

// A refused key or an unusable reply is an ignore, never an error.
func TestHearFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		reply  string
	}{
		{"bad key", http.StatusUnauthorized, ""},
		{"run not offered", http.StatusOK, `{"kind":"quick","run":"warp","answers":[],"why":"w"}`},
	} {
		srv := fakeAPI(t, tc.status, tc.reply, nil)
		got := New("sk-test", nil, scriptai.WithBaseURL(srv.URL)).Hear(context.Background(), screen(ModeIdle))
		if got.Kind != KindIgnore || got.Why == "" {
			t.Fatalf("%s: %+v", tc.name, got)
		}
	}
}

// At the game's own prompt the terminal goes to the model and its keys
// come back.
func TestHearPrompt(t *testing.T) {
	var req map[string]any
	srv := fakeAPI(t, http.StatusOK, `{"kind":"keys","keys":"n","why":"no instructions"}`, &req)
	h := Hearing{Text: "no", Mode: ModePrompt, Screen: []string{"", "Show instructions? (Y/N)"}}
	got := New("sk-test", nil, scriptai.WithBaseURL(srv.URL)).Hear(context.Background(), h)
	if got.Kind != KindKeys || got.Keys != "n" {
		t.Fatalf("heard %+v", got)
	}
	if msg, _ := json.Marshal(req["messages"]); !strings.Contains(string(msg), "Show instructions? (Y/N)") ||
		!strings.Contains(string(msg), `\"mode\":\"prompt\"`) {
		t.Fatalf("message %s", msg)
	}
}

// At the game's own prompt an order comes back as a plan with the keys
// that back out of the prompt first.
func TestHearOrderAtPrompt(t *testing.T) {
	srv := fakeAPI(t, http.StatusOK, `{"kind":"plan","goal":"Explore until a trade pair turns up","keys":"n","why":"an order, not an answer"}`, nil)
	got := New("sk-test", nil, scriptai.WithBaseURL(srv.URL)).Hear(context.Background(), screen(ModePrompt))
	if got.Kind != KindPlan || got.Keys != "n" || got.Goal != "Explore until a trade pair turns up" {
		t.Fatalf("heard %+v", got)
	}
}
