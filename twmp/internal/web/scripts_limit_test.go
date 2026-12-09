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

func (w *tokenWriter) Write(_ context.Context, history []assist.Exchange, ask string, _ assist.TraderView) (assist.Exchange, error) {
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
	if _, err := o.Writer.Write(context.Background(), []assist.Exchange{{Source: src}}, "x", nil); err == nil {
		t.Fatal("helper asked past the limit")
	}

	// With more asks allowed, the token limit stops it once reached.
	st.srv.site.Env[sitecfg.AsksPerDay] = 0
	st.srv.site.Env[sitecfg.AskTokensPerDay] = 300
	if _, err := o.Writer.Write(context.Background(), []assist.Exchange{{Source: src}}, "x", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := o.Writer.Write(context.Background(), []assist.Exchange{{Source: src}}, "x", nil); err == nil {
		t.Fatal("asked past the token limit")
	}
}

// tokenAnswerer is the model, faked: each question takes rounds calls
// of n tokens, and it keeps the questions it was given.
type tokenAnswerer struct {
	used      func(int)
	n, rounds int
	got       []string
}

func (a *tokenAnswerer) Answer(_ context.Context, q string, _ assist.TraderView) (assist.GameAnswer, error) {
	a.got = append(a.got, q)
	for range a.rounds {
		a.used(a.n)
	}
	return assist.GameAnswer{Lines: []string{"yes"}}, nil
}

// Ask about the game is offered only with a key, counts each question
// once whatever its tool rounds, stops at its own daily count, and its
// tokens count toward the day's token limit with Ask's.
func TestQuestionDailyLimits(t *testing.T) {
	st := newSite(t)
	ta := &tokenAnswerer{n: 100, rounds: 3}
	st.srv.newAnswerer = func(_, _ string, used func(int)) assist.Answerer { ta.used = used; return ta }
	st.srv.site.Env[sitecfg.QuestionsPerDay] = 2
	st.srv.site.Env[sitecfg.AskTokensPerDay] = 0
	b := st.browser(t)
	email := uniqueEmail()
	st.signInByEmail(t, b, email, uniqueHandle())
	u, err := users.ByEmail(context.Background(), st.pool, email)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if o := st.srv.helperOptions(ctx, u.ID); o.Answerer != nil {
		t.Fatal("Ask about the game without a key")
	}
	b.post("/account/claude-key", url.Values{"key": {"sk-ant-api03-" + strings.Repeat("k", 40) + "Q9zZ"}})
	o := st.srv.helperOptions(ctx, u.ID)
	if o.Answerer == nil {
		t.Fatal("no Ask about the game with a key")
	}
	for i := range 2 {
		if _, err := o.Answerer.Answer(ctx, "how do I rob?", nil); err != nil {
			t.Fatalf("question %d: %v", i, err)
		}
	}
	if _, err := o.Answerer.Answer(ctx, "and steal?", nil); err == nil || !strings.Contains(err.Error(), "question limit") {
		t.Fatalf("third question: %v", err)
	}
	n, _ := st.srv.scripts.QuestionUse(ctx, u.ID)
	asks, tokens, _ := st.srv.scripts.AskUse(ctx, u.ID)
	if n != 2 || asks != 0 || tokens != 600 || len(ta.got) != 2 {
		t.Fatalf("%d questions, %d asks, %d tokens, %d sent", n, asks, tokens, len(ta.got))
	}
	// The tokens are the day's, Ask's and questions' together.
	st.srv.site.Env[sitecfg.QuestionsPerDay] = 0
	st.srv.site.Env[sitecfg.AskTokensPerDay] = 600
	if _, err := o.Answerer.Answer(ctx, "x", nil); err == nil {
		t.Fatal("asked past the token limit")
	}
	if _, err := o.Writer.Write(ctx, []assist.Exchange{{Source: "meta = {\"name\": \"x\"}\ndef main(a):\n    pass\n"}}, "x", nil); err == nil {
		t.Fatal("a script ask passed the token limit questions used")
	}
}
