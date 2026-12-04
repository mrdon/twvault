package web

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/tw103d/fixes"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// A new game starts with every bug fix on; the creator can switch any
// off, and the game page says which it has.
func TestCreateGameBugFixes(t *testing.T) {
	st := newSite(t)
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())

	_, _, body := owner.get("/games/new")
	for _, f := range fixes.All {
		if !strings.Contains(body, `name="fix" value="`+f.ID+`" checked`) {
			t.Errorf("fix %s isn't on by default", f.ID)
		}
	}
	// The creator's choice survives picking a preset (app.js's link).
	_, _, body = owner.get("/games/new?preset=ww2&fixes=1&fix=colonists")
	if !strings.Contains(body, `value="colonists" checked`) || strings.Contains(body, `value="take-all" checked`) {
		t.Error("the fixes chosen before the preset were lost")
	}

	for _, want := range [][]string{{"negatives", "take-all"}, {}} {
		f := newGameForm("Fixes " + uniqueHandle())
		f["fix"] = want
		code, loc, _ := owner.post("/games", f)
		if code != http.StatusSeeOther {
			t.Fatalf("create: %d", code)
		}
		u, err := universes.Get(context.Background(), st.svc.Pool, strings.TrimPrefix(loc, "/games/"), "")
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(u.Fixes, want) {
			t.Errorf("fixes = %v, want %v", u.Fixes, want)
		}
		_, _, body := owner.get(loc)
		page := []string{">Fighter/shield overload<", ">Corporate megaholds<"}
		if len(want) == 0 {
			page = []string{"None: 1.03d as it shipped"}
		}
		for _, p := range page {
			if !strings.Contains(body, p) {
				t.Errorf("game page lacks %q", p)
			}
		}
	}
}
