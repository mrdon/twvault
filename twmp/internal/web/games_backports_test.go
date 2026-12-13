package web

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/tw103d/fixes"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// Backports are off in a new form, survive picking a preset, and are
// stored with the game's fixes when chosen, and only then; the game page
// and Browse games say which.
func TestCreateBackportsGame(t *testing.T) {
	st := newSite(t)
	ctx := context.Background()
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())

	box := `name="backport" value="` + fixes.SingleStep + `"`
	if _, _, body := owner.get("/games/new"); !strings.Contains(body, box+`>`) {
		t.Error("the single-step backport isn't offered, off, in a new form")
	}
	if _, _, body := owner.get("/games/new?preset=ww2&backport=" + fixes.SingleStep); !strings.Contains(body, box+` checked>`) {
		t.Error("a backport chosen before a preset was lost")
	}

	for _, chosen := range []bool{true, false} {
		f := newGameForm("Backports " + uniqueHandle())
		f["fix"] = []string{"negatives"}
		if chosen {
			f.Set("backport", fixes.SingleStep)
		}
		code, loc, _ := owner.post("/games", f)
		if code != http.StatusSeeOther {
			t.Fatalf("create (chosen %v): %d", chosen, code)
		}
		id := strings.TrimPrefix(loc, "/games/")
		st.waitReady(t, id)
		u, err := universes.Get(ctx, st.svc.Pool, id, "")
		if err != nil {
			t.Fatal(err)
		}
		want := "negatives"
		if chosen {
			want += "," + fixes.SingleStep
		}
		if got := strings.Join(u.Fixes, ","); got != want || len(u.Backports()) != map[bool]int{true: 1}[chosen] {
			t.Errorf("chosen %v: stored fixes %v", chosen, u.Fixes)
		}
		if got := gameEdits(u, 0); strings.Contains(got, "Single-step autopilot") != chosen {
			t.Errorf("chosen %v: Browse games says %q", chosen, got)
		}
		_, _, body := owner.get(loc)
		line := "<dt>Backports</dt><dd>None</dd>"
		if chosen {
			line = `<dt>Backports</dt><dd><span title="From TradeWars 2002 2.0 beta 0.18`
		}
		if !strings.Contains(body, line) {
			t.Errorf("chosen %v: game page lacks %q", chosen, line)
		}
	}

	// Each list takes only its own kind.
	for field, id := range map[string]string{"fix": fixes.SingleStep, "backport": "negatives"} {
		f := newGameForm("Bad " + uniqueHandle())
		f[field] = []string{id}
		if code, _, _ := owner.post("/games", f); code != http.StatusBadRequest {
			t.Errorf("%s as a %s: %d", id, field, code)
		}
	}
}
