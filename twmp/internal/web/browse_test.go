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
	var pubLoc string
	for _, g := range []struct{ name, vis string }{{pub, "public"}, {priv, "invite"}} {
		f := newGameForm(g.name)
		f.Set("visibility", g.vis)
		_, loc, _ := owner.post("/games", f)
		st.waitReady(t, strings.TrimPrefix(loc, "/games/"))
		if g.vis == "public" {
			pubLoc = loc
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

	// Signed in, Browse is current and My games isn't.
	_, _, body = owner.get("/browse")
	if !strings.Contains(body, `href="/browse" aria-current="page"`) || strings.Contains(body, `href="/games" aria-current="page"`) {
		t.Error("signed in, the nav highlights the wrong page on Browse")
	}
}
