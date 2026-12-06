package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/universes"
)

// A game sells itself in Browse games with its picture, name, description
// and how much it's played; only its creator can change the listing.
func TestGameListing(t *testing.T) {
	st := newSite(t)
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())

	name := "Listed " + uniqueHandle()
	f := newGameForm(name)
	f.Set("visibility", "public")
	f.Set("description", "  Fast trades, 250 turns a day.  ")
	f.Set("preset", "ww2") // the edit it started from is kept
	f.Set("allow_helpers", "1")
	f.Set("allow_assist", "1")
	code, loc, cbody := owner.post("/games", f)
	if code != http.StatusSeeOther {
		t.Fatalf("create: %d %s", code, flashOf(cbody))
	}
	id := strings.TrimPrefix(loc, "/games/")
	st.waitReady(t, id)

	stranger := st.browser(t)
	st.signInByEmail(t, stranger, uniqueEmail(), uniqueHandle())
	_, _, body := stranger.get("/browse")
	for _, want := range []string{name, "Fast trades, 250 turns a day.", "1 player", "0 calls this week", "/art/" + id + ".svg",
		// The line veterans choose by.
		`<p class="gcard-rules">250 turns a day · World War II · 2 add-ons · Helpers allowed</p>`} {
		if !strings.Contains(body, want) {
			t.Errorf("browse card lacks %q", want)
		}
	}

	edit := func() url.Values { return url.Values{"name": {"Renamed " + name}, "description": {"New pitch."}} }
	if code, _, _ := stranger.post(loc+"/listing", edit()); code != 403 {
		t.Errorf("stranger edited the listing: %d", code)
	}
	if code, l, _ := owner.post(loc+"/listing", edit()); code != http.StatusSeeOther || !strings.Contains(l, "ok=listing") {
		t.Fatalf("edit listing: %d %s", code, l)
	}
	long := url.Values{"name": {name}, "description": {strings.Repeat("x", universes.MaxDescription+1)}}
	if code, _, body := owner.post(loc+"/listing", long); code != 400 || !strings.Contains(body, "under 300 characters") {
		t.Errorf("long description: %d", code)
	}
	if code, _, _ := owner.post(loc+"/art", nil); code != http.StatusSeeOther {
		t.Fatalf("another picture: %d", code)
	}
	u, err := universes.Get(context.Background(), st.svc.Pool, id, "")
	if err != nil {
		t.Fatal(err)
	}
	if u.Name != "Renamed "+name || u.Description != "New pitch." || u.ArtPath() != "/art/"+id+"-1.svg" {
		t.Errorf("listing = %q %q %s", u.Name, u.Description, u.ArtPath())
	}
	if code, _, _ := stranger.get(u.ArtPath()); code != 200 {
		t.Errorf("picture: %d", code)
	}
}

func flashOf(body string) string {
	if i := strings.Index(body, "flash err"); i >= 0 {
		return body[i:min(len(body), i+200)]
	}
	return ""
}
