package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/scriptai"
)

// pageAnswerer is the model, faked: one answer with a source, or the
// refusal for anything about essays.
type pageAnswerer struct{}

func (pageAnswerer) Answer(_ context.Context, q string, view assist.TraderView) (assist.GameAnswer, error) {
	if view != nil { // no game on the scripts page: no trader tools
		return assist.GameAnswer{}, errors.New("a game view on the scripts page")
	}
	if strings.Contains(q, "essay") {
		return assist.GameAnswer{}, scriptai.ErrNotGame
	}
	return assist.GameAnswer{Lines: []string{"Rob at -100 alignment <or lower>."},
		Sources: []assist.SourceLink{{Label: "TWTIPS 1.2, STEALROB", URL: "https://twvault.twdata.org/guides/twtips12.html#s-STEALROB-1"}}}, nil
}

// With a key the scripts page asks about the game and shows the answer
// with its sources; a refusal is a terse note.
func TestScriptsPageQuestion(t *testing.T) {
	st := newSite(t)
	st.srv.newAnswerer = func(string, string, func(int)) assist.Answerer { return pageAnswerer{} }
	b := st.browser(t)
	st.signInByEmail(t, b, uniqueEmail(), uniqueHandle())
	if _, _, body := b.get("/account/scripts"); strings.Contains(body, "Ask about the game</span>") {
		t.Fatal("question box without a key")
	}
	if code, _, _ := b.post("/account/question", url.Values{"q": {"how do I rob?"}}); code != http.StatusBadRequest {
		t.Fatalf("no key: %d", code)
	}
	b.post("/account/claude-key", url.Values{"key": {"sk-ant-api03-" + strings.Repeat("k", 40) + "Q9zZ"}})
	if _, _, body := b.get("/account/scripts"); !strings.Contains(body, "Ask about the game</span>") {
		t.Fatal("no question box with a key")
	}
	code, _, body := b.post("/account/question", url.Values{"q": {"how do I rob?"}})
	if code != http.StatusOK || !strings.Contains(body, "Rob at -100 alignment &lt;or lower&gt;.") ||
		!strings.Contains(body, `href="https://twvault.twdata.org/guides/twtips12.html#s-STEALROB-1" target="_blank" rel="noopener noreferrer">TWTIPS 1.2, STEALROB</a>`) {
		t.Fatalf("answer: %d", code)
	}
	code, _, body = b.post("/account/question", url.Values{"q": {"write my essay"}})
	if code != http.StatusBadRequest || !strings.Contains(body, "only answers questions about playing 1.03d") {
		t.Fatalf("refusal: %d", code)
	}
}
