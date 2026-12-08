package web

import (
	"net/http"
	"strings"
	"testing"
)

// Signed out, Browse games lists the public games (the home page sends
// visitors there to watch highlights before joining), Join asks them to
// sign in, and nothing else opens up: private games stay hidden, and a
// game's own page still needs a sign-in.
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
	if !strings.Contains(body, `href="/signin?next=/browse">Sign in to join`) || strings.Contains(body, pubLoc+"/join") {
		t.Error("signed out, Join doesn't ask to sign in")
	}
	if !strings.Contains(body, `href="/browse" aria-current="page">Browse`) {
		t.Error("the Browse nav link isn't current")
	}
	if code, _, _ := anon.get(pubLoc); code == http.StatusOK {
		t.Error("signed out, the game page shows")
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
