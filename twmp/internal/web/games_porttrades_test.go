package web

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/tw103d/fixes"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// Port trades are on in a new form, survive picking a preset, and are
// stored with the game's fixes when chosen, and only then; the game page
// says which.
func TestCreatePortTradesGame(t *testing.T) {
	st := newSite(t)
	ctx := context.Background()
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())

	const on = `name="port_trades" value="1" checked>`
	if _, _, body := owner.get("/games/new"); !strings.Contains(body, on) {
		t.Error("port trades aren't on in a new form")
	}
	if _, _, body := owner.get("/games/new?preset=ww2&port_trades=0"); strings.Contains(body, on) {
		t.Error("port trades switched off came back on after a preset")
	}

	for _, shown := range []bool{true, false} {
		f := newGameForm("Ports " + uniqueHandle())
		f["fix"] = []string{"negatives"}
		if shown {
			f.Set("port_trades", "1")
		}
		code, loc, _ := owner.post("/games", f)
		if code != http.StatusSeeOther {
			t.Fatalf("create (shown %v): %d", shown, code)
		}
		id := strings.TrimPrefix(loc, "/games/")
		st.waitReady(t, id)
		u, err := universes.Get(ctx, st.svc.Pool, id, "")
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"negatives"}
		if shown {
			want = append(want, fixes.PortTrade)
		}
		if strings.Join(u.Fixes, ",") != strings.Join(want, ",") || u.PortTrades() != shown {
			t.Errorf("shown %v: stored fixes %v", shown, u.Fixes)
		}
		_, _, body := owner.get(loc)
		line := "<dt>Port trades</dt><dd>Not shown</dd>"
		if shown {
			line = "<dt>Port trades</dt><dd>Shown"
		}
		if !strings.Contains(body, line) || strings.Contains(body, ">Port trades</span>") {
			t.Errorf("shown %v: game page lacks %q, or lists the patch as a bug fix", shown, line)
		}
	}

	// The patch asked for as a bug fix is refused.
	f := newGameForm("Bad " + uniqueHandle())
	f["fix"] = []string{fixes.PortTrade}
	if code, _, _ := owner.post("/games", f); code != http.StatusBadRequest {
		t.Errorf("port trades as a bug fix: %d", code)
	}
}
