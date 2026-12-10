package scriptai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// fakeAPI is the Messages API, faked: it hands over script with
// write_script (then would say it did), and keeps each request's body.
func fakeAPI(t *testing.T, script string) (*httptest.Server, *[]map[string]any) {
	var got []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		got = append(got, body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "msg_1", "type": "message", "role": "assistant", "model": body["model"],
			"content":     reply(len(got) == 1, script),
			"stop_reason": map[bool]string{true: "tool_use", false: "end_turn"}[len(got) == 1],
			"usage":       map[string]any{"input_tokens": 10, "output_tokens": 20},
		})
	}))
	t.Cleanup(srv.Close)
	return srv, &got
}

// The chosen model is the one asked; "" and anything not offered are
// Sonnet. Haiku has no server-side fallback, so it's sent none.
func TestWriteSendsTheChosenModel(t *testing.T) {
	for _, tc := range []struct {
		choice, want string
		fallback     bool
	}{
		{"", "claude-sonnet-5-5", true},
		{"claude-sonnet-5-5", "claude-sonnet-5-5", true},
		{"claude-opus-5-5", "claude-opus-5-5", true},
		{"claude-haiku-5-5", "claude-haiku-5-5", false},
		{"gpt-9", "claude-sonnet-5-5", true},
	} {
		srv, got := fakeAPI(t, good)
		var used int
		w := New("sk-ant-test", tc.choice, func(n int) { used += n }, WithBaseURL(srv.URL))
		if _, err := w.Write(context.Background(), nil, "go to 2", nil); err != nil {
			t.Fatalf("%q: %v", tc.choice, err)
		}
		body := (*got)[0]
		// A script that passes ends the turn: no call to sign off.
		if used != 30 || len(*got) != 1 {
			t.Errorf("%q: %d calls used %d tokens, want 1 and 30", tc.choice, len(*got), used)
		}
		if body["cache_control"] == nil || body["output_config"].(map[string]any)["effort"] != writeEffort {
			t.Errorf("%q: cache_control %v, output_config %v", tc.choice, body["cache_control"], body["output_config"])
		}
		if body["model"] != tc.want {
			t.Errorf("%q: sent model %v, want %s", tc.choice, body["model"], tc.want)
		}
		if _, ok := body["fallbacks"]; ok != tc.fallback {
			t.Errorf("%q: fallbacks sent %v", tc.choice, ok)
		}
		if _, ok := body["thinking"]; ok {
			t.Errorf("%q: thinking set", tc.choice)
		}
		if body["max_tokens"] != float64(MaxTokens) {
			t.Errorf("%q: max_tokens %v", tc.choice, body["max_tokens"])
		}
		// The API doc and facts are one cached block, after the rules.
		sys, _ := body["system"].([]any)
		if len(sys) != 2 || sys[1].(map[string]any)["cache_control"] == nil {
			t.Errorf("%q: system %v", tc.choice, sys)
		}
	}
}

func TestChoice(t *testing.T) {
	if m, ok := Choice(""); !ok || m.ID != "claude-sonnet-5-5" {
		t.Fatalf("default %+v", m)
	}
	for _, bad := range []string{"claude-sonnet-4-6", "CLAUDE-OPUS-5-5", " claude-opus-5-5"} {
		if _, ok := Choice(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
	for _, m := range Models {
		if c, ok := Choice(m.ID); !ok || c != m {
			t.Errorf("%s not offered", m.ID)
		}
	}
}

// reply is fakeAPI's content: the write_script call first, then text.
func reply(first bool, script string) []map[string]any {
	if first {
		return []map[string]any{{"type": "tool_use", "id": "w1", "name": toolWrite, "input": map[string]any{"source": script, "summary": "Hops."}}}
	}
	return []map[string]any{{"type": "text", "text": "Done."}}
}
