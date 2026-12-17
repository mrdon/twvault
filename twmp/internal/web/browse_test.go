package web

import (
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// Signed out, Browse games lists the public games (the home page sends
// visitors there to watch highlights before joining) and their pages
// open, Join asks them to sign in and comes back to the game, and
// private games stay hidden.
func TestBrowseSignedOut(t *testing.T) {
	st := newSite(t)
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())
	pub, priv := "Open "+uniqueHandle(), "Hidden "+uniqueHandle()
	var pubLoc, privLoc string
	for _, g := range []struct{ name, vis string }{{pub, "public"}, {priv, "invite"}} {
		f := newGameForm(g.name)
		f.Set("visibility", g.vis)
		_, loc, _ := owner.post("/games", f)
		st.waitReady(t, strings.TrimPrefix(loc, "/games/"))
		if g.vis == "public" {
			pubLoc = loc
		} else {
			privLoc = loc
		}
	}

	anon := st.browser(t)
	code, _, body := anon.get("/browse")
	if code != 200 || !strings.Contains(body, pub) || strings.Contains(body, priv) {
		t.Fatalf("signed-out browse: %d\n%s", code, body)
	}
	if !strings.Contains(body, `href="/signin?next=`+pubLoc+`">Join`) || strings.Contains(body, pubLoc+"/join") {
		t.Error("signed out, Join doesn't ask to sign in")
	}
	if !strings.Contains(body, `href="/browse" aria-current="page">Browse`) {
		t.Error("the Browse nav link isn't current")
	}
	code, _, body = anon.get(pubLoc)
	if code != http.StatusOK || !strings.Contains(body, `<details class="advanced mt" open>`) ||
		!strings.Contains(body, `<a class="btn primary big" href="/signin?next=`+pubLoc+`">`) ||
		strings.Contains(body, pubLoc+"/join") || strings.Contains(body, pubLoc+"/happened") {
		t.Errorf("signed-out game page: %d\n%s", code, body)
	}
	if code, _, _ := anon.get(privLoc); code != http.StatusNotFound {
		t.Errorf("signed out, a private game's page: %d", code)
	}
	// Join's sign-in lands back on the game, where Join is a button.
	if code, _, body := anon.get("/signin?next=" + pubLoc); code != 200 || !strings.Contains(body, `value="`+pubLoc+`"`) {
		t.Errorf("sign-in drops the game: %d", code)
	}
	joiner := st.browser(t)
	if dest := st.signInNext(t, joiner, pubLoc); dest != pubLoc {
		t.Errorf("after sign-in, sent to %q, want %q", dest, pubLoc)
	}
	if _, _, body := joiner.get(pubLoc); !strings.Contains(body, `action="`+pubLoc+`/join"`) {
		t.Error("after sign-in, the game's Join isn't there")
	}
	if code, loc, _ := joiner.post(pubLoc+"/join", nil); code != http.StatusSeeOther || !strings.Contains(loc, "ok=joined") {
		t.Errorf("join after sign-in: %d %s", code, loc)
	}
	// An outside next is dropped, wherever it's given.
	for _, bad := range []string{"//evil.example/x", "https://evil.example/x", "/\\evil.example", "/\t/evil.example"} {
		if dest := st.signInNext(t, st.browser(t), bad); dest != "/games" {
			t.Errorf("next %q sent to %q", bad, dest)
		}
	}

	// Signed in, someone browsing reads a public game's log and sees its
	// settings before joining, but nothing of a private game.
	visitor := st.browser(t)
	st.signInByEmail(t, visitor, uniqueEmail(), uniqueHandle())
	if code, _, body := visitor.get(pubLoc + "/happened"); code != 200 || !strings.Contains(body, "Daily Log") ||
		strings.Contains(body, "Your calls") {
		t.Errorf("visitor's game log: %d\n%s", code, body)
	}
	if code, _, body := visitor.get(pubLoc); code != 200 || !strings.Contains(body, `<details class="advanced mt" open>`) ||
		!strings.Contains(body, pubLoc+"/happened") {
		t.Errorf("visitor's game page hides the settings or the log: %d", code)
	}
	if code, _, _ := visitor.get(privLoc + "/happened"); code == 200 {
		t.Error("visitor reads a private game's log")
	}
	// The Big Bang status app.js polls, so the page needn't refresh.
	if code, _, body := visitor.get(pubLoc + "/status"); code != 200 || !strings.Contains(body, `"status":"ready"`) || !strings.Contains(body, `"step":6,"steps":6`) {
		t.Errorf("game status: %d %s", code, body)
	}
	if code, _, _ := visitor.get(privLoc + "/status"); code == 200 {
		t.Error("visitor gets a private game's status")
	}

	// Signed in, Browse is current and My games isn't.
	_, _, body = owner.get("/browse")
	if !strings.Contains(body, `href="/browse" aria-current="page"`) || strings.Contains(body, `href="/games" aria-current="page"`) {
		t.Error("signed in, the nav highlights the wrong page on Browse")
	}
}

// signInNext signs a new caller in by email with a return path, picks
// a handle, and returns where they're sent last.
func (st *site) signInNext(t *testing.T, b *browser, next string) string {
	t.Helper()
	email := uniqueEmail()
	if code, _, _ := b.post("/signin/email", url.Values{"email": {email}, "next": {next}}); code != http.StatusSeeOther {
		t.Fatalf("request link: %d", code)
	}
	m := linkRE.FindStringSubmatch(st.mail.last().Body)
	if m == nil {
		t.Fatalf("mail = %+v", st.mail.last())
	}
	_, loc, _ := b.post("/signin/link", url.Values{"t": {m[1]}})
	_, _, body := b.get(loc)
	f := url.Values{"handle": {uniqueHandle()}}
	if v := hiddenNext.FindStringSubmatch(body); v != nil {
		f.Set("next", html.UnescapeString(v[1]))
	} else {
		f.Set("next", next) // a forged form: welcome must check it too
	}
	_, loc, _ = b.post("/welcome", f)
	return loc
}

var hiddenNext = regexp.MustCompile(`name="next" value="([^"]*)"`)
