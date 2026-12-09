package web

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/users"
)

// postHelperPrefs POSTs as assist-prefs.js does: JSON, the CSRF token in
// its header (csrf "" sends none).
func (b *browser) postHelperPrefs(body, csrf string) int {
	b.t.Helper()
	req, _ := http.NewRequest(http.MethodPost, b.base+"/account/helper", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	resp, err := b.c.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

// A layout and skin picked on one computer show on another: the play
// page hands the account's choice to the browser.
func TestHelperPrefsFollowTheAccount(t *testing.T) {
	st := newSite(t)
	email := uniqueEmail()
	home := st.browser(t)
	st.signInByEmail(t, home, email, uniqueHandle())
	code, game, _ := home.post("/games", newGameForm("Prefs "+uniqueHandle()))
	if code != http.StatusSeeOther {
		t.Fatalf("create: %d", code)
	}
	st.waitReady(t, strings.TrimPrefix(game, "/games/"))
	if _, _, body := home.get(game + "/play"); !strings.Contains(body, `data-layout=""`) || !strings.Contains(body, `data-prefs-url="/account/helper"`) {
		t.Fatalf("play page before any choice lacks the empty prefs")
	}
	if code := home.postHelperPrefs(`{"layout":"hud","skin":"lcars"}`, home.csrf()); code != http.StatusNoContent {
		t.Fatalf("save: %d", code)
	}
	if code := home.postHelperPrefs(`{"layout":"off","skin":""}`, home.csrf()); code != http.StatusNoContent {
		t.Fatalf("save off: %d", code)
	}
	if code := home.postHelperPrefs(`{"layout":"hud","skin":"lcars"}`, home.csrf()); code != http.StatusNoContent {
		t.Fatalf("save again: %d", code)
	}

	work := st.browser(t)
	st.signInByEmail(t, work, email, "") // the handle was picked at home
	_, _, body := work.get(game + "/play")
	if !strings.Contains(body, `data-layout="hud"`) || !strings.Contains(body, `data-skins="{&#34;hud&#34;:&#34;lcars&#34;}"`) {
		i := strings.Index(body, "data-layout")
		t.Fatalf("other computer's play page lacks the account's choice: %.120s", body[max(i, 0):])
	}
}

// Signed out, without the CSRF token, or naming a layout or skin the
// page doesn't offer: refused, nothing saved.
func TestHelperPrefsRefused(t *testing.T) {
	st := newSite(t)
	email := uniqueEmail()
	b := st.browser(t)
	st.signInByEmail(t, b, email, uniqueHandle())
	stranger := st.browser(t)
	if code := stranger.postHelperPrefs(`{"layout":"hud","skin":"lcars"}`, stranger.csrf()); code == http.StatusNoContent {
		t.Fatalf("signed out: %d", code)
	}
	for _, tc := range []struct{ name, csrf string }{{"no csrf", ""}, {"forged csrf", "forged"}} {
		if code := b.postHelperPrefs(`{"layout":"hud","skin":"lcars"}`, tc.csrf); code != http.StatusForbidden {
			t.Fatalf("%s: %d", tc.name, code)
		}
	}
	for _, bad := range []string{`{"layout":"panel","skin":"win95"}`, `{"layout":"hud","skin":"windows"}`, `{"layout":""}`, `not json`} {
		if code := b.postHelperPrefs(bad, b.csrf()); code != http.StatusBadRequest {
			t.Fatalf("%s: %d", bad, code)
		}
	}
	u, err := users.ByEmail(context.Background(), st.svc.Pool, email)
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := users.GetHelperPrefs(context.Background(), st.svc.Pool, u.ID); p.Layout != "" {
		t.Fatalf("refused prefs saved: %+v", p)
	}
}
