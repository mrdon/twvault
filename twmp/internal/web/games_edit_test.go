package web

import (
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var actionRE = regexp.MustCompile(`action="([^"]+)"`)

// actions are the forms a page offers, in order.
func actions(body string) []string {
	var out []string
	for _, m := range actionRE.FindAllStringSubmatch(body, -1) {
		out = append(out, m[1])
	}
	return out
}

// The game page shows its creator what a player sees, plus an Edit
// link; the creator's controls are on the Edit page, which only the
// creator can open.
func TestGameEditPage(t *testing.T) {
	st := newSite(t)
	owner, loc := st.readyGame(t, "public")
	player := st.browser(t)
	st.signInByEmail(t, player, uniqueEmail(), uniqueHandle())
	player.post(loc+"/join", nil)

	_, _, mine := owner.get(loc)
	_, _, theirs := player.get(loc)
	if !strings.Contains(mine, `href="`+loc+`/edit"`) {
		t.Error("the creator's game page has no Edit link")
	}
	if strings.Contains(theirs, loc+"/edit") {
		t.Error("a player sees the Edit link")
	}
	if a, b := actions(mine), actions(theirs); !slices.Equal(a, b) {
		t.Errorf("creator's forms %v, a player's %v", a, b)
	}
	for _, own := range []string{"/listing", "/art", "/invite", "/visibility", "/helpers", "/dayends", "/delete"} {
		if strings.Contains(mine, `action="`+loc+own) {
			t.Errorf("the game page has the creator's %s form", own)
		}
	}

	code, _, edit := owner.get(loc + "/edit")
	if code != http.StatusOK {
		t.Fatalf("creator's edit page: %d", code)
	}
	for _, own := range []string{"/listing", "/art", "/invite", "/visibility", "/helpers", "/dayends", "/delete"} {
		if !strings.Contains(edit, `action="`+loc+own) {
			t.Errorf("the edit page lacks the %s form", own)
		}
	}
	if code, _, _ := player.get(loc + "/edit"); code != http.StatusForbidden {
		t.Errorf("a player's edit page: %d", code)
	}
	stranger := st.browser(t)
	st.signInByEmail(t, stranger, uniqueEmail(), uniqueHandle())
	if code, _, _ := stranger.get(loc + "/edit"); code != http.StatusForbidden {
		t.Errorf("a stranger's edit page: %d", code)
	}

	// The creator's forms come back to the Edit page.
	if code, l, _ := owner.post(loc+"/visibility", map[string][]string{"visibility": {"public"}}); code != http.StatusSeeOther ||
		!strings.HasPrefix(l, loc+"/edit") {
		t.Errorf("visibility: %d %s", code, l)
	}
}
