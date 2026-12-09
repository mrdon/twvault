package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// The creator allows helpers on the new-game form and can change it in
// the game's settings; each member then picks theirs on the game page.
func TestHelperSettings(t *testing.T) {
	st := newSite(t)
	ctx := context.Background()
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())
	// Both helpers start allowed; the creator can untick either.
	if _, _, body := owner.get("/games/new"); !strings.Contains(body, `name="allow_helpers" value="1" checked`) ||
		!strings.Contains(body, `name="allow_assist" value="1" checked`) ||
		!strings.Contains(body, "Trade Wars Helper 8.8") || !strings.Contains(body, "Kelvin Helper") {
		t.Fatal("new game form lacks the helper switches")
	}
	if _, _, body := owner.get("/games/new?allow_helpers=1&allow_assist=0"); !strings.Contains(body, `name="allow_helpers" value="1" checked`) ||
		strings.Contains(body, `name="allow_assist" value="1" checked`) {
		t.Error("the switches aren't kept across a preset pick")
	}

	f := newGameForm("Helped " + uniqueHandle())
	f.Set("allow_helpers", "1")
	f.Set("allow_assist", "1")
	f.Set("visibility", "public")
	code, loc, _ := owner.post("/games", f)
	if code != http.StatusSeeOther {
		t.Fatalf("create: %d", code)
	}
	id := strings.TrimPrefix(loc, "/games/")
	st.waitReady(t, id)
	_, _, body := owner.get(loc)
	for _, want := range []string{"<dd>Kelvin Helper and period helpers</dd>", "Your helper"} {
		if !strings.Contains(body, want) {
			t.Errorf("game page lacks %q", want)
		}
	}
	if _, _, edit := owner.get(loc + "/edit"); !strings.Contains(edit, `action="/games/`+id+`/helpers"`) {
		t.Error("edit page lacks the helpers form")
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
	// Kelvin Helper is allowed, so a player who hasn't chosen gets it.
	if _, _, body := player.get(loc); !strings.Contains(body, `<option value="" selected>Kelvin Helper (built in)</option>`) ||
		strings.Contains(body, `value="twhelp" selected`) {
		t.Error("Kelvin Helper isn't the default")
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
	if code, _, _ := owner.post(loc+"/helper", url.Values{"helper": {"twhelp"}}); code != http.StatusSeeOther {
		t.Fatalf("owner chooses: %d", code)
	}
	if _, _, body := owner.get(loc); !strings.Contains(body, `value="twhelp" selected`) {
		t.Error("the owner's choice isn't kept")
	}
	if _, _, body := player.get(loc); !strings.Contains(body, `<option value="" selected>Kelvin Helper (built in)</option>`) {
		t.Error("one player's choice shows for another")
	}
	// Without Kelvin Helper, a player who hasn't chosen gets TW Helper,
	// and the direct call is "No helper".
	if code, _, _ := owner.post(loc+"/helpers", url.Values{"allow_helpers": {"1"}}); code != http.StatusSeeOther {
		t.Fatalf("disallow Kelvin Helper: %d", code)
	}
	third := st.browser(t)
	st.signInByEmail(t, third, uniqueEmail(), uniqueHandle())
	third.post(loc+"/join", nil)
	if _, _, body := third.get(loc); !strings.Contains(body, `value="twhelp" selected`) || !strings.Contains(body, `<option value="">No helper</option>`) {
		t.Error("without Kelvin Helper, TW Helper isn't the default")
	}

	// The creator turns period helpers off and keeps Kelvin Helper: the
	// choice no longer applies, and players can't choose.
	if code, _, _ := owner.post(loc+"/helpers", url.Values{"allow_assist": {"1"}}); code != http.StatusSeeOther {
		t.Fatalf("disallow: %d", code)
	}
	u, err := universes.Get(ctx, st.svc.Pool, id, "")
	if err != nil || u.AllowHelpers || !u.AllowAssist {
		t.Fatalf("allow %v assist %v: %v", u.AllowHelpers, u.AllowAssist, err)
	}
	if _, _, body := player.get(loc); strings.Contains(body, "Your helper") || !strings.Contains(body, "<dd>Kelvin Helper only</dd>") {
		t.Error("helper choice still offered")
	}
	if code, _, _ := player.post(loc+"/helper", url.Values{"helper": {""}}); code != http.StatusForbidden {
		t.Errorf("chose with helpers off: %d", code)
	}

	// Then Kelvin Helper too.
	if code, _, _ := owner.post(loc+"/helpers", url.Values{}); code != http.StatusSeeOther {
		t.Fatalf("disallow all: %d", code)
	}
	if _, _, body := owner.get(loc); !strings.Contains(body, "<dd>Not allowed</dd>") {
		t.Error("helpers still shown as allowed")
	}
}

// The built-in helper gets no notebook, so doesn't start beside a call,
// in a game whose creator doesn't allow it.
func TestNotebookOnlyWhereAllowed(t *testing.T) {
	s := &Server{notebooks: fakeNotebooks{}}
	if s.notebookFor(&universes.Universe{ID: "g", AllowAssist: true}, "p") == nil {
		t.Error("no notebook where Kelvin Helper is allowed")
	}
	if s.notebookFor(&universes.Universe{ID: "g", AllowHelpers: true}, "p") != nil {
		t.Error("a notebook where Kelvin Helper isn't allowed")
	}
	if (&Server{}).notebookFor(&universes.Universe{AllowAssist: true}, "p") != nil {
		t.Error("a notebook with the built-in helper off")
	}
}

type fakeNotebooks struct{}

func (fakeNotebooks) For(_, _ string) assist.Store { return fakeStore{} }

// fakeStore is a notebook nobody opens: embedding keeps it a Store
// whatever the interface holds.
type fakeStore struct{ assist.Store }
