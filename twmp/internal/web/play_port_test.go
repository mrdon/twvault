package web

import (
	"regexp"
	"strings"
	"testing"
)

// The play page has the port panel's container, hidden until the
// helper's first View, within the CSP: no inline style or script, and
// classes its own stylesheet defines.
func TestPlayPortPanel(t *testing.T) {
	st := newSite(t)
	owner, game := st.readyGame(t, "invite")
	code, _, body := owner.get(game + "/play")
	if code != 200 {
		t.Fatalf("play page: %d", code)
	}
	panel := regexp.MustCompile(`<aside class="panel portpanel" id="port-panel"[^>]*>.*?</aside>`).FindString(body)
	if panel == "" {
		t.Fatal("no port panel on the play page")
	}
	if !strings.Contains(panel, " hidden>") || !strings.Contains(panel, `<span class="ptitle">`) || !strings.Contains(panel, `<div class="portbody">`) {
		t.Errorf("port panel = %s", panel)
	}
	if strings.Contains(panel, "style") || regexp.MustCompile(`\son[a-z]+=`).MatchString(panel) {
		t.Errorf("port panel isn't CSP-safe: %s", panel)
	}
	for _, f := range []string{"/static/portpanel.js", "/static/portpanel.css"} {
		if !strings.Contains(body, f) {
			t.Errorf("play page doesn't load %s", f)
		}
	}
	css, err := staticFS.ReadFile("static/portpanel.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, cls := range []string{".portpanel", ".portbody", ".withport"} {
		if !strings.Contains(string(css), cls) {
			t.Errorf("portpanel.css has no %s", cls)
		}
	}
	// The script draws with DOM nodes and classes: no markup strings,
	// no inline styles (both off under the CSP).
	js, err := staticFS.ReadFile("static/portpanel.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"innerHTML", ".style", "setAttribute(\"style\""} {
		if strings.Contains(string(js), bad) {
			t.Errorf("portpanel.js uses %s", bad)
		}
	}
}
