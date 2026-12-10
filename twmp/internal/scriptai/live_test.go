//go:build live

package scriptai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"github.com/mrdon/twvault/archives/guides"
	"github.com/mrdon/twvault/twmp/internal/assist"
)

// Against the real API, on $ANTHROPIC_API_KEY (make -C twmp live-ai):
// a script, a player's edit and a change to it, and a game question,
// each call's usage logged, cache reads included. Costs a few cents.

type usageLog struct {
	mu    sync.Mutex
	calls []map[string]any
}

// proxy forwards to the API and keeps each reply's usage.
func (u *usageLog) proxy(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		req, _ := http.NewRequestWithContext(r.Context(), r.Method, defaultBaseURL+r.URL.Path, bytes.NewReader(body))
		req.Header = r.Header.Clone()
		req.Header.Del("Accept-Encoding") // so Go decompresses the reply here
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer res.Body.Close()
		out, _ := io.ReadAll(res.Body)
		var reply struct {
			StopReason string         `json:"stop_reason"`
			Usage      map[string]any `json:"usage"`
		}
		_ = json.Unmarshal(out, &reply)
		u.mu.Lock()
		u.calls = append(u.calls, reply.Usage)
		u.mu.Unlock()
		t.Logf("  %d %s usage %v req-id %s", res.StatusCode, reply.StopReason, reply.Usage, res.Header.Get("Request-Id"))
		if res.StatusCode != 200 {
			t.Logf("  body %s", out)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(res.StatusCode)
		_, _ = w.Write(out)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestLive(t *testing.T) {
	key := os.Getenv("ANTHROPIC_API_KEY")
	if key == "" {
		t.Skip("ANTHROPIC_API_KEY not set")
	}
	var u usageLog
	srv := u.proxy(t)
	ctx := assist.WithProgress(context.Background(), func(n string) { t.Logf("progress: %s", n) })

	t.Log("== new script")
	w := New(key, "", func(n int) { t.Logf("  counted %d tokens", n) }, WithBaseURL(srv.URL))
	ex, err := w.Write(ctx, nil, "Move to sector 1, then buy fuel ore at the port there until my holds are full.", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("reply: %s\nwarnings: %v\n%s", ex.Reply, ex.Warnings, ex.Source)

	t.Log("== player edit, then a change")
	edited := ex
	edited.Ask, edited.Reply = "", ""
	edited.Source = "# my note: keep this line\n" + ex.Source
	ex2, err := w.Write(ctx, []assist.Exchange{ex, edited}, "Make the sector an ask instead of always 1.", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("reply: %s\nwarnings: %v\n%s", ex2.Reply, ex2.Warnings, ex2.Source)
	if !bytes.Contains([]byte(ex2.Source), []byte("keep this line")) {
		t.Error("the player's edit was lost")
	}

	t.Log("== planet busting")
	bust, err := w.Write(ctx, nil, "Write a script to automate the planet busting loop. first, see if I have the inventory necessary (gen torp and atomic detonators). if so, loop until one is at 0, then safe move to stardock and buy max, then save move back to where I started and loop that. do until a certain amount of exp or money that I configure", nil)
	if err != nil {
		t.Fatalf("planet busting: %v", err)
	}
	t.Logf("reply: %s\nwarnings: %v\n%s", bust.Reply, bust.Warnings, bust.Source)
	for _, call := range []string{"genesis(", "destroy_planet(", "buy("} {
		if !bytes.Contains([]byte(bust.Source), []byte(call)) {
			t.Errorf("the busting script doesn't call %s", call)
		}
	}

	t.Log("== a script the API can't do")
	_, err = w.Write(ctx, nil, "Attack any ship that enters my sector with all my fighters.", nil)
	var cant CantError
	if !errors.As(err, &cant) {
		t.Errorf("attacking: %v, want a CantError", err)
	}
	t.Logf("can't: %v", err)

	t.Log("== game question")
	ix, err := guides.Default()
	if err != nil {
		t.Fatal(err)
	}
	a := NewAnswerer(key, "", ix, func(n int) { t.Logf("  counted %d tokens", n) }, WithBaseURL(srv.URL))
	ans, err := a.Answer(ctx, "How do I get my alignment low enough to rob ports?", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("answer: %q sources %v", ans.Lines, ans.Sources)

	read := 0.0
	for _, c := range u.calls {
		if n, ok := c["cache_read_input_tokens"].(float64); ok {
			read += n
		}
	}
	if read == 0 {
		t.Error("no cache reads in any call")
	}
}
