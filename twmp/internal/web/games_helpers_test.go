package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/universes"
)

// The creator allows helpers on the new-game form and can change it in
// the game's settings; each member then picks theirs on the game page.
func TestHelperSettings(t *testing.T) {
	st := newSite(t)
	ctx := context.Background()
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())
	if _, _, body := owner.get("/games/new"); !strings.Contains(body, `name="allow_helpers"`) ||
		!strings.Contains(body, "Trade Wars Helper 8.8") {
		t.Fatal("new game form has no helper switch")
	}
	if _, _, body := owner.get("/games/new?allow_helpers=1"); !strings.Contains(body, `name="allow_helpers" value="1" checked`) {
		t.Error("the switch isn't kept across a preset pick")
	}

	f := newGameForm("Helped " + uniqueHandle())
	f.Set("allow_helpers", "1")
	f.Set("visibility", "public")
	code, loc, _ := owner.post("/games", f)
	if code != http.StatusSeeOther {
		t.Fatalf("create: %d", code)
	}
	id := strings.TrimPrefix(loc, "/games/")
	st.waitReady(t, id)
	_, _, body := owner.get(loc)
	for _, want := range []string{"<dd>Allowed</dd>", "Your helper", `action="/games/` + id + `/helpers"`} {
		if !strings.Contains(body, want) {
			t.Errorf("game page lacks %q", want)
		}
	}

	player := st.browser(t)
	st.signInByEmail(t, player, uniqueEmail(), uniqueHandle())
	if code, _, _ := player.post(loc+"/helper", url.Values{"helper": {"twhelp"}}); code != http.StatusForbidden {
		t.Errorf("non-member chose a helper: %d", code)
	}
	player.post(loc+"/join", nil)
	if code, _, _ := player.post(loc+"/helpers", url.Values{}); code != http.StatusForbidden {
		t.Errorf("a player changed the game's helper setting: %d", code)
	}
	if code, _, _ := player.post(loc+"/helper", url.Values{"helper": {"bogus"}}); code != http.StatusBadRequest {
		t.Errorf("unknown helper: %d", code)
	}
	if code, l, _ := player.post(loc+"/helper", url.Values{"helper": {"twhelp"}}); code != http.StatusSeeOther || !strings.Contains(l, "ok=helper") {
		t.Fatalf("choose helper: %d %s", code, l)
	}
	if _, _, body := player.get(loc); !strings.Contains(body, `value="twhelp" selected`) || !strings.Contains(body, "It calls the game as it starts") {
		t.Error("the player's choice isn't shown")
	}
	if code, _, _ := player.post(loc+"/helper", url.Values{"helper": {""}}); code != http.StatusSeeOther {
		t.Fatalf("choose none: %d", code)
	}
	if _, _, body := player.get(loc); strings.Contains(body, `value="twhelp" selected`) {
		t.Error("choosing no helper didn't stick")
	}
	if _, _, body := owner.get(loc); !strings.Contains(body, `value="twhelp" selected`) {
		t.Error("one player's choice shows for another")
	}

	// The creator turns helpers off: the choice no longer applies, and
	// players can't choose.
	if code, _, _ := owner.post(loc+"/helpers", url.Values{}); code != http.StatusSeeOther {
		t.Fatalf("disallow: %d", code)
	}
	u, err := universes.Get(ctx, st.svc.Pool, id, "")
	if err != nil || u.AllowHelpers {
		t.Fatalf("still allowed: %v", err)
	}
	if _, _, body := player.get(loc); strings.Contains(body, "Your helper") || !strings.Contains(body, "<dd>Not allowed</dd>") {
		t.Error("helper choice still offered")
	}
	if code, _, _ := player.post(loc+"/helper", url.Values{"helper": {""}}); code != http.StatusForbidden {
		t.Errorf("chose with helpers off: %d", code)
	}
}
