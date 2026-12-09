package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/sitecfg"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// tokenWriter is the model, faked: each Write reports n tokens used.
type tokenWriter struct {
	used func(int)
	n    int
}

func (w *tokenWriter) Write(_ context.Context, history []assist.Exchange, ask string) (assist.Exchange, error) {
	w.used(w.n)
	return assist.Exchange{Ask: ask, Source: history[len(history)-1].Source}, nil
}

// Ask stops at the day's limits, set by the admin settings: a count of
// asks, then the tokens Claude reported.
func TestAskDailyLimits(t *testing.T) {
	st := newSite(t)
	tw := &tokenWriter{n: 100}
	st.srv.newWriter = func(_, _ string, used func(int)) assist.Writer { tw.used = used; return tw }
	st.srv.site.Env[sitecfg.AsksPerDay] = 2
	st.srv.site.Env[sitecfg.AskTokensPerDay] = 0
	b := st.browser(t)
	email := uniqueEmail()
	st.signInByEmail(t, b, email, uniqueHandle())
	u, err := users.ByEmail(context.Background(), st.pool, email)
	if err != nil {
		t.Fatal(err)
	}
	src := "meta = {\"name\": \"Hop\"}\ndef main(a):\n    move(2)\n"
	b.post("/account/scripts", url.Values{"source": {src}})
	_, _, body := b.get("/account/scripts")
	page := "/account/scripts/" + scriptLinkRE.FindStringSubmatch(body)[1]
	key := "sk-ant-api03-" + strings.Repeat("k", 40) + "Q9zZ"
	b.post("/account/claude-key", url.Values{"key": {key}})

	for i := range 2 {
		if code, _, _ := b.post(page+"/ask", url.Values{"ask": {"again"}}); code != http.StatusSeeOther {
			t.Fatalf("ask %d: %d", i, code)
		}
	}
	code, _, body := b.post(page+"/ask", url.Values{"ask": {"again"}})
	if code != http.StatusTooManyRequests || !strings.Contains(body, "Ask limit is used up") {
		t.Fatalf("third ask: %d", code)
	}
	if asks, tokens, _ := st.srv.scripts.AskUse(context.Background(), u.ID); asks != 2 || tokens != 200 {
		t.Fatalf("use %d asks, %d tokens", asks, tokens)
	}

	// The in-game helper's Ask is held to the same limits.
	o := st.srv.helperOptions(context.Background(), u.ID)
	if _, err := o.Writer.Write(context.Background(), []assist.Exchange{{Source: src}}, "x"); err == nil {
		t.Fatal("helper asked past the limit")
	}

	// With more asks allowed, the token limit stops it once reached.
	st.srv.site.Env[sitecfg.AsksPerDay] = 0
	st.srv.site.Env[sitecfg.AskTokensPerDay] = 300
	if _, err := o.Writer.Write(context.Background(), []assist.Exchange{{Source: src}}, "x"); err != nil {
		t.Fatal(err)
	}
	if _, err := o.Writer.Write(context.Background(), []assist.Exchange{{Source: src}}, "x"); err == nil {
		t.Fatal("asked past the token limit")
	}
}
