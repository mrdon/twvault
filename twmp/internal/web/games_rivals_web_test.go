package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/universes"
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
	if code != 200 || rivalRows(body) != 1 || !strings.Contains(body, `value="merchant" selected`) {
		t.Fatalf("add a rival: %d", code)
	}
	f = withRivals(newGameForm(name), krell, "pirate", "Madame Oro", "baron")
	f.Set("add_rival", "1")
	if _, _, body := owner.post("/games", f); rivalRows(body) != 3 ||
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
	_, _, body = owner.get(loc + "/edit")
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

// rivalRows counts the form's rival rows, leaving out the empty one in
// the <template> that app.js copies.
func rivalRows(body string) int {
	rows, _, _ := strings.Cut(body, `<template id="rivaltemplate">`)
	return strings.Count(rows, `name="rival_name"`)
}

// Fast Start fills the form with its settings and five named rivals,
// and "Add a rival" names the new one; the day ends when every player
// is done unless the creator picks midnight.
func TestFastStartPreset(t *testing.T) {
	st := newSite(t)
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())
	code, _, body := owner.get("/games/new?preset=fast")
	rows, _, _ := strings.Cut(body, `<template id="rivaltemplate">`)
	if code != 200 || rivalRows(body) != 5 || strings.Contains(rows, `name="rival_name" value=""`) ||
		!strings.Contains(body, `name="turns_per_day" value="1000"`) || !strings.Contains(body, `value="all_done" selected`) {
		t.Fatalf("fast start form: %d\n%s", code, body)
	}
	f := newGameForm("Named " + uniqueHandle())
	f.Set("add_rival", "1")
	_, _, body = owner.post("/games", f)
	if rows, _, _ := strings.Cut(body, `<template id="rivaltemplate">`); rivalRows(body) != 1 || strings.Contains(rows, `name="rival_name" value=""`) {
		t.Error("an added rival has no name")
	}

	for _, c := range []struct{ ends, want string }{{"", universes.DayAllDone}, {"midnight", universes.DayAtMidnight}} {
		f := newGameForm("Day " + uniqueHandle())
		if c.ends != "" {
			f.Set("day_ends", c.ends)
		}
		_, loc, _ := owner.post("/games", f)
		u, err := universes.Get(context.Background(), st.svc.Pool, strings.TrimPrefix(loc, "/games/"), "")
		if err != nil || u.DayEnds != c.want {
			t.Errorf("day_ends %q: got %v %v, want %s", c.ends, u, err, c.want)
		}
	}
}
