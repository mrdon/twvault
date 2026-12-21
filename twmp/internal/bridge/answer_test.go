package bridge

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/scriptai"
)

// Answer sends the session, the ship and the question as data and
// gives back the answer, or Defer for a question about the game.
func TestAnswer(t *testing.T) {
	for _, tc := range []struct {
		name, reply string
		want        Reply
	}{
		{"answer", `{"defer":false,"answer":"Sector 67 was suspect, so I stopped."}`, Reply{Answer: "Sector 67 was suspect, so I stopped."}},
		{"defer", `{"defer":true}`, Reply{Defer: true}},
		{"empty answer", `{"defer":false,"answer":"  "}`, Reply{Defer: true}},
	} {
		var req map[string]any
		srv := fakeTool(t, "reply", http.StatusOK, tc.reply, &req)
		tokens := 0
		got := New("sk-test", func(n int) { tokens += n }, scriptai.WithBaseURL(srv.URL)).Answer(context.Background(),
			Asking{Question: "why did it <stop>", Log: []string{"Failed: Sector 67 is suspect"}, State: "sector 12"})
		if got != tc.want {
			t.Fatalf("%s: %+v", tc.name, got)
		}
		if tokens != 15 {
			t.Fatalf("%s: tokens %d", tc.name, tokens)
		}
		msg, _ := json.Marshal(req["messages"])
		if !strings.Contains(string(msg), "Sector 67 is suspect") || !strings.Contains(string(msg), "sector 12") ||
			!strings.Contains(string(msg), "why did it ‹stop›") {
			t.Fatalf("%s: message %s", tc.name, msg)
		}
	}
}

// Long logs keep their newest lines, long lines and answers are cut,
// an empty question never reaches Claude, and a refused key is an
// answer saying so.
func TestAnswerLimits(t *testing.T) {
	var req map[string]any
	srv := fakeTool(t, "reply", http.StatusOK, `{"defer":false,"answer":"`+strings.Repeat("a", maxAnswerW+50)+`"}`, &req)
	var log []string
	for i := range MaxLog + 5 {
		log = append(log, fmt.Sprintf("line %d %s", i, strings.Repeat("x", maxLogW)))
	}
	got := New("sk-test", nil, scriptai.WithBaseURL(srv.URL)).Answer(context.Background(), Asking{Question: "why", Log: log})
	if n := len([]rune(got.Answer)); n != maxAnswerW+1 { // cut, with an ellipsis
		t.Fatalf("answer %d runes", n)
	}
	msg, _ := json.Marshal(req["messages"])
	if strings.Contains(string(msg), "line 4 ") || !strings.Contains(string(msg), "line 5 ") ||
		!strings.Contains(string(msg), fmt.Sprintf("line %d ", MaxLog+4)) || strings.Contains(string(msg), strings.Repeat("x", maxLogW)) {
		t.Fatalf("log not trimmed")
	}

	called := false
	srv = httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	t.Cleanup(srv.Close)
	if got := New("sk-test", nil, scriptai.WithBaseURL(srv.URL)).Answer(context.Background(), Asking{Question: "  "}); got.Answer == "" || called {
		t.Fatalf("empty question: %+v called=%v", got, called)
	}

	srv = fakeTool(t, "reply", http.StatusUnauthorized, "", nil)
	if got := New("sk-test", nil, scriptai.WithBaseURL(srv.URL)).Answer(context.Background(), Asking{Question: "why"}); got.Defer || got.Answer == "" {
		t.Fatalf("bad key: %+v", got)
	}
}
