package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/scriptai"
)

// changeWriter is the model, faked: it moves one sector further than
// the script it was given, and keeps what it was sent.
type changeWriter struct {
	mu   sync.Mutex
	sent [][]assist.Exchange
}

func (w *changeWriter) Write(_ context.Context, history []assist.Exchange, ask string, view assist.TraderView) (assist.Exchange, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.sent = append(w.sent, history)
	if view != nil { // no game on a script's page: no trader tools
		return assist.Exchange{}, errors.New("a game view on the script page")
	}
	if ask == "do my homework" {
		return assist.Exchange{}, scriptai.ErrNotScript
	}
	src := strings.Replace(history[len(history)-1].Source, "move(2)", "move(3)", 1)
	return assist.Exchange{Ask: ask, Source: src, Warnings: []string{"check <this>"}}, nil
}

// On a script's page the player asks Claude for a change, reads the new
// version in full, and saves it over the source; the conversation is
// kept and listed.
func TestScriptPageConversation(t *testing.T) {
	st := newSite(t)
	w := &changeWriter{}
	st.srv.newWriter = func(string, string, func(int)) assist.Writer { return w }
	b := st.browser(t)
	st.signInByEmail(t, b, uniqueEmail(), uniqueHandle())
	src := "meta = {\"name\": \"Hop\"}\ndef main(a):\n    move(2)\n"
	if code, _, _ := b.post("/account/scripts", url.Values{"source": {src}}); code != http.StatusSeeOther {
		t.Fatalf("save: %d", code)
	}
	_, _, body := b.get("/account/scripts")
	id := scriptLinkRE.FindStringSubmatch(body)[1]
	page := "/account/scripts/" + id
	if _, _, body := b.get(page); strings.Contains(body, "Ask Claude") {
		t.Fatal("Ask without a key")
	}
	key := "sk-ant-api03-" + strings.Repeat("k", 40) + "Q9zZ"
	if code, _, _ := b.post("/account/claude-key", url.Values{"key": {key}}); code != http.StatusSeeOther {
		t.Fatalf("set key: %d", code)
	}

	code, loc, _ := b.post(page+"/ask", url.Values{"ask": {"go to 3"}})
	if code != http.StatusSeeOther || !strings.HasPrefix(loc, page+"?v=") {
		t.Fatalf("ask: %d %s", code, loc)
	}
	// The model got the script as it stood, pasted, to change.
	if len(w.sent) != 1 || len(w.sent[0]) != 1 || w.sent[0][0].Source != src || w.sent[0][0].Ask != "" {
		t.Fatalf("sent %+v", w.sent)
	}
	_, _, body = b.get(loc)
	for _, want := range []string{"New version", "    move(3)", "Warning: check &lt;this&gt;", "go to 3", "(the script as it stood)"} {
		if !strings.Contains(body, want) {
			t.Fatalf("no %q:\n%s", want, body)
		}
	}
	v := strings.TrimSuffix(strings.TrimPrefix(loc, page+"?v="), "#proposal")
	if code, _, _ := b.post(page+"/use", url.Values{"v": {"nope"}}); code != http.StatusBadRequest {
		t.Fatalf("unknown version: %d", code)
	}
	if code, _, _ := b.post(page+"/use", url.Values{"v": {v}}); code != http.StatusSeeOther {
		t.Fatalf("use: %d", code)
	}
	if _, _, body := b.get(page); !strings.Contains(body, "    move(3)") || strings.Contains(body, "New version") {
		t.Fatalf("after save:\n%s", body)
	}

	// A follow-up carries the conversation: the old version and the ask.
	b.post(page+"/ask", url.Values{"ask": {"and back"}})
	if len(w.sent) != 2 || len(w.sent[1]) != 2 || w.sent[1][1].Ask != "go to 3" {
		t.Fatalf("follow-up sent %+v", w.sent)
	}
	// Anything but a script gets a short note, nothing of the reply.
	if code, _, body := b.post(page+"/ask", url.Values{"ask": {"do my homework"}}); code != http.StatusBadRequest || !strings.Contains(body, "Ask only writes scripts.") {
		t.Fatalf("not a script: %d", code)
	}

	// Someone else can't ask about it or save a version.
	other := st.browser(t)
	st.signInByEmail(t, other, uniqueEmail(), uniqueHandle())
	if code, _, _ := other.post(page+"/use", url.Values{"v": {v}}); code != http.StatusNotFound {
		t.Fatalf("someone else saved: %d", code)
	}
	if code, _, _ := other.post(page+"/ask", url.Values{"ask": {"x"}}); code != http.StatusNotFound {
		t.Fatalf("someone else asked: %d", code)
	}
}
