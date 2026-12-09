package web

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/universes"
)

// The game's owner can delete it; its players can't.
func TestOwnerDeletesGame(t *testing.T) {
	st := newSite(t)
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())
	f := newGameForm("Doomed " + uniqueHandle())
	f.Set("visibility", "public")
	code, loc, _ := owner.post("/games", f)
	if code != http.StatusSeeOther {
		t.Fatalf("create: %d", code)
	}
	id := strings.TrimPrefix(loc, "/games/")
	st.waitReady(t, id)
	if _, _, body := owner.get(loc + "/edit"); !strings.Contains(body, `action="/games/`+id+`/delete"`) {
		t.Error("owner sees no Delete game button")
	}

	player := st.browser(t)
	st.signInByEmail(t, player, uniqueEmail(), uniqueHandle())
	player.post(loc+"/join", nil)
	if _, _, body := player.get(loc); strings.Contains(body, "/delete") {
		t.Error("a player sees the Delete game button")
	}
	if code, _, _ := player.post(loc+"/delete", nil); code != http.StatusForbidden {
		t.Errorf("a player deleted the game: %d", code)
	}

	if code, l, _ := owner.post(loc+"/delete", nil); code != http.StatusSeeOther || l != "/games?ok=gamegone" {
		t.Fatalf("delete: %d %s", code, l)
	}
	if _, err := universes.Get(context.Background(), st.svc.Pool, id, ""); err == nil {
		t.Error("the game is still there")
	}
	if code, _, _ := owner.get(loc); code != http.StatusNotFound {
		t.Errorf("deleted game's page: %d", code)
	}
}
