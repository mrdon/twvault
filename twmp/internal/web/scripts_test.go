package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/users"
)

const testSecret = "web-test-secret-0123456789abcdef0123"

type nopWriter struct{}

func (nopWriter) Write(context.Context, []assist.Exchange, string, assist.TraderView) (assist.Exchange, error) {
	return assist.Exchange{}, nil
}

var scriptLinkRE = regexp.MustCompile(`href="/account/scripts/([0-9a-f-]{36})"`)

func TestScriptsPage(t *testing.T) {
	st := newSite(t)
	var model string // the model the last writer was made with
	st.srv.newWriter = func(_, m string, _ func(int)) assist.Writer { model = m; return nopWriter{} }
	b := st.browser(t)
	email := uniqueEmail()
	st.signInByEmail(t, b, email, uniqueHandle())
	u, err := users.ByEmail(context.Background(), st.pool, email)
	if err != nil {
		t.Fatal(err)
	}

	// No key: the helper gets the player's scripts but no Ask.
	if o := st.srv.helperOptions(context.Background(), u.ID); o.Scripts == nil || o.Writer != nil {
		t.Fatalf("options without a key: %+v", o)
	}

	// A script that doesn't parse is shown back with the problem.
	if code, _, body := b.post("/account/scripts", url.Values{"source": {"def main(a): pass\n"}}); code != http.StatusBadRequest || !strings.Contains(body, "meta") {
		t.Fatalf("bad script: %d", code)
	}
	// A form past the cap is refused before anything reads it; one just
	// over a script's length is refused without echoing it back.
	if code, _, _ := b.post("/account/scripts", url.Values{"source": {strings.Repeat("x", scriptFormLimit)}}); code != http.StatusRequestEntityTooLarge {
		t.Fatalf("huge form: %d", code)
	}
	long := strings.Repeat("#", assist.MaxScriptSource+1)
	if code, _, body := b.post("/account/scripts", url.Values{"source": {long}}); code != http.StatusBadRequest || strings.Contains(body, long[:1000]) {
		t.Fatalf("long script: %d", code)
	}
	src := "meta = {\"name\": \"Hop <b>\", \"description\": \"One warp.\"}\ndef main(a):\n    move(2)\n"
	if code, loc, _ := b.post("/account/scripts", url.Values{"source": {src}}); code != http.StatusSeeOther || loc != "/account/scripts?ok=script" {
		t.Fatalf("save: %d %s", code, loc)
	}
	// Without CSRF the save is refused.
	if code, _, _ := b.post("/account/scripts", url.Values{"source": {src}, "csrf": {"nope"}}); code != http.StatusForbidden {
		t.Fatalf("no csrf: %d", code)
	}
	_, _, body := b.get("/account/scripts")
	m := scriptLinkRE.FindStringSubmatch(body)
	if m == nil || !strings.Contains(body, "Hop &lt;b&gt;") {
		t.Fatalf("list:\n%s", body)
	}
	// The source reads back whole, escaped.
	if code, _, body := b.get("/account/scripts/" + m[1]); code != 200 || !strings.Contains(body, "    move(2)") || !strings.Contains(body, `&#34;Hop &lt;b&gt;&#34;`) {
		t.Fatalf("read: %d\n%s", code, body)
	}
	// The helper's own scripts are listed and readable, not deletable.
	if !strings.Contains(body, `href="/account/scripts/builtin/smart_move"`) {
		t.Fatal("no built-in scripts listed")
	}
	if code, _, body := b.get("/account/scripts/builtin/smart_move"); code != 200 || !strings.Contains(body, "scan(&#34;density&#34;)") || strings.Contains(body, "/delete") {
		t.Fatalf("built-in: %d\n%s", code, body)
	}
	if code, _, _ := b.get("/account/scripts/builtin/nope"); code != http.StatusNotFound {
		t.Fatalf("no such built-in: %d", code)
	}
	// Someone else can't read it.
	other := st.browser(t)
	st.signInByEmail(t, other, uniqueEmail(), uniqueHandle())
	if code, _, _ := other.get("/account/scripts/" + m[1]); code != http.StatusNotFound {
		t.Fatalf("someone else read it: %d", code)
	}

	// A key turns on Ask; only its last 4 show, and it can be removed.
	if code, _, _ := b.post("/account/claude-key", url.Values{"key": {"hello"}}); code != http.StatusBadRequest {
		t.Fatalf("bad key: %d", code)
	}
	// No model choice without a key, and none shown.
	if _, _, body := b.get("/account/scripts"); strings.Contains(body, `name="model"`) {
		t.Fatal("model choice shown with no key")
	}
	if code, _, _ := b.post("/account/claude-model", url.Values{"model": {"claude-opus-5-5"}}); code != http.StatusBadRequest {
		t.Fatalf("model with no key: %d", code)
	}
	key := "sk-ant-api03-" + strings.Repeat("k", 40) + "Q9zZ"
	if code, _, _ := b.post("/account/claude-key", url.Values{"key": {key}}); code != http.StatusSeeOther {
		t.Fatalf("set key: %d", code)
	}
	if _, _, body := b.get("/account/scripts"); strings.Contains(body, key[:20]) || !strings.Contains(body, "…Q9zZ") {
		t.Fatal("key shown, or no hint")
	}
	if o := st.srv.helperOptions(context.Background(), u.ID); o.Writer == nil || model != "claude-sonnet-5-5" {
		t.Fatalf("no Ask with a key, or not Sonnet by default (%q)", model)
	}
	// The model is chosen from a fixed list beside the key.
	if _, _, body := b.get("/account/scripts"); !strings.Contains(body, `<option value="claude-sonnet-5-5" selected>`) {
		t.Fatalf("Sonnet not the default:\n%s", body)
	}
	for _, bad := range []string{"", "gpt-9", "claude-sonnet-4-6"} {
		if code, _, _ := b.post("/account/claude-model", url.Values{"model": {bad}}); code != http.StatusBadRequest {
			t.Fatalf("model %q: %d", bad, code)
		}
	}
	if code, loc, _ := b.post("/account/claude-model", url.Values{"model": {"claude-haiku-5-5"}}); code != http.StatusSeeOther || loc != "/account/scripts?ok=model" {
		t.Fatalf("set model: %d %s", code, loc)
	}
	if _, _, body := b.get("/account/scripts"); !strings.Contains(body, `<option value="claude-haiku-5-5" selected>`) {
		t.Fatal("choice not shown")
	}
	if o := st.srv.helperOptions(context.Background(), u.ID); o.Writer == nil || model != "claude-haiku-5-5" {
		t.Fatalf("Ask made with %q", model)
	}
	if code, _, _ := b.post("/account/claude-key/delete", nil); code != http.StatusSeeOther {
		t.Fatalf("remove key: %d", code)
	}
	if o := st.srv.helperOptions(context.Background(), u.ID); o.Writer != nil {
		t.Fatal("Ask after the key was removed")
	}

	if code, _, _ := b.post("/account/scripts/"+m[1]+"/delete", nil); code != http.StatusSeeOther {
		t.Fatalf("delete: %d", code)
	}
	if _, _, body := b.get("/account/scripts"); scriptLinkRE.MatchString(body) {
		t.Fatal("still listed after delete")
	}
}
