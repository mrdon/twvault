package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// The creator adds rivals one at a time on the new-game form; joiners
// see them on the invite page, and everyone on the game page.
func TestCreateGameWithRivals(t *testing.T) {
	st := newSite(t)
	owner := st.browser(t)
	ownerHandle := uniqueHandle()
	st.signInByEmail(t, owner, uniqueEmail(), ownerHandle)
	name := "Rivals " + uniqueHandle()
	krell := uniqueHandle() // a name a player could take later

	// "Add a rival" shows the form again with a row to fill in.
	f := newGameForm(name)
	f.Set("add_rival", "1")
	code, _, body := owner.post("/games", f)
	if code != 200 || strings.Count(body, `name="rival_name"`) != 1 || !strings.Contains(body, `value="merchant" selected`) {
		t.Fatalf("add a rival: %d", code)
	}
	f = withRivals(newGameForm(name), krell, "pirate", "Madame Oro", "baron")
	f.Set("add_rival", "1")
	if _, _, body := owner.post("/games", f); strings.Count(body, `name="rival_name"`) != 3 ||
		!strings.Contains(body, krell) {
		t.Fatal("a second add lost the rivals")
	}

	// Problems come back with the rivals as typed.
	for _, c := range []struct {
		form url.Values
		want string
	}{
		{withRivals(newGameForm(name), "Oro", "baron", "ORO", "pirate"), "share a name"},
		{withRivals(newGameForm(name), ownerHandle, "baron"), "your trader name"},
		{withRivals(newGameForm(name), "Oro", "wizard"), "preset"},
	} {
		if code, _, body := owner.post("/games", c.form); code != 400 || !strings.Contains(body, c.want) {
			t.Errorf("%v: %d, want %q", c.form["rival_name"], code, c.want)
		}
	}

	f = withRivals(newGameForm(name), krell, "pirate", "Madame Oro", "baron")
	f["rival_boldness"] = []string{"9", ""}
	code, loc, _ := owner.post("/games", f)
	if code != http.StatusSeeOther {
		t.Fatalf("create: %d", code)
	}
	st.waitReady(t, strings.TrimPrefix(loc, "/games/"))
	_, _, body = owner.get(loc)
	for _, want := range []string{"Computer rivals", krell, "pirate", "Madame Oro", "baron"} {
		if !strings.Contains(body, want) {
			t.Errorf("game page lacks %q", want)
		}
	}

	owner.post(loc+"/invite", nil)
	_, _, body = owner.get(loc)
	m := inviteRE.FindStringSubmatch(body)
	if m == nil {
		t.Fatal("no invite link")
	}
	friend := st.browser(t)
	st.signInByEmail(t, friend, uniqueEmail(), uniqueHandle())
	code, _, body = friend.get(m[0])
	if code != 200 {
		t.Fatalf("invite page: %d", code)
	}
	for _, want := range []string{"Computer rivals", krell, "(pirate)", "Madame Oro", "(baron)"} {
		if !strings.Contains(body, want) {
			t.Errorf("join page lacks %q", want)
		}
	}
	if code, _, _ := friend.post("/join", url.Values{"t": {m[1]}}); code != http.StatusSeeOther {
		t.Errorf("join: %d", code)
	}

	// A player whose handle is a rival's name would be its trader: they
	// can't join.
	twin := st.browser(t)
	st.signInByEmail(t, twin, uniqueEmail(), krell)
	if code, _, body := twin.post("/join", url.Values{"t": {m[1]}}); code != http.StatusConflict ||
		!strings.Contains(body, "trades under your name") {
		t.Errorf("rival's namesake joined: %d", code)
	}
}

// withRivals adds rivals to a posted form, as name/preset pairs with
// blank dials.
func withRivals(f url.Values, pairs ...string) url.Values {
	for k, v := range rivalForm(pairs...) {
		f[k] = v
	}
	return f
}
