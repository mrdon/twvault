package web

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/audit"
	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// Settings are server-wide and the caps count every game, so this runs
// on its own database.
func TestAdminSettingsAndGames(t *testing.T) {
	st := newSiteOn(t, testdb.Fresh(t), true)
	adminB, userB := st.browser(t), st.browser(t)
	adminEmail := uniqueEmail()
	st.signInByEmail(t, adminB, adminEmail, uniqueHandle())
	st.signInByEmail(t, userB, uniqueEmail(), uniqueHandle())
	grantAdmin(t, st, adminEmail)

	if code, _, _ := userB.get("/admin/settings"); code != http.StatusForbidden {
		t.Fatalf("non-admin saw settings: %d", code)
	}
	if code, _, _ := userB.post("/admin/settings/max_games_per_user", map[string][]string{"value": {"9"}}); code != http.StatusForbidden {
		t.Fatalf("non-admin changed a setting: %d", code)
	}
	code, _, body := adminB.get("/admin/settings")
	if code != 200 || !strings.Contains(body, "Games per user") || !strings.Contains(body, "built-in default") {
		t.Fatalf("settings page: %d", code)
	}
	if code, _, body := adminB.post("/admin/settings/max_games_per_user", map[string][]string{"value": {"-1"}}); code != 400 ||
		!strings.Contains(body, "whole number from 0") {
		t.Fatalf("bad value: %d", code)
	}

	// Lower the cap to 1: it applies to the very next game.
	if code, loc, _ := adminB.post("/admin/settings/max_games_per_user", map[string][]string{"value": {"1"}}); code != http.StatusSeeOther {
		t.Fatalf("save: %d %s", code, loc)
	}
	if code, _, body := adminB.get("/admin/settings?ok=setting"); code != 200 || !strings.Contains(body, "set by") {
		t.Fatalf("saved setting not shown as an admin's")
	}
	if code, _, _ := userB.post("/games", newGameForm("First")); code != http.StatusSeeOther {
		t.Fatalf("first game: %d", code)
	}
	if code, _, body := userB.post("/games", newGameForm("Second")); code != 400 || !strings.Contains(body, "as many games") {
		t.Fatalf("second game past a cap of 1: %d", code)
	}
	if code, _, _ := adminB.post("/admin/settings/max_games_per_user", map[string][]string{"action": {"reset"}}); code != http.StatusSeeOther {
		t.Fatalf("reset: %d", code)
	}
	if code, _, _ := userB.post("/games", newGameForm("Second")); code != http.StatusSeeOther {
		t.Fatalf("game after reset to the default of 3: %d", code)
	}

	// Games: listed, searchable, deletable.
	code, _, body = adminB.get("/admin/games?q=Second")
	if code != 200 || !strings.Contains(body, "Second") || strings.Contains(body, ">First<") {
		t.Fatalf("game search: %d", code)
	}
	list, err := universes.Search(context.Background(), st.svc.Pool, "Second", 10, 0)
	if err != nil || len(list) != 1 {
		t.Fatalf("search: %v %d", err, len(list))
	}
	id := list[0].ID
	if code, _, _ := userB.post("/admin/games/"+id+"/delete", nil); code != http.StatusForbidden {
		t.Fatalf("non-admin deleted a game: %d", code)
	}
	if code, _, _ := adminB.post("/admin/games/"+id+"/delete", nil); code != http.StatusSeeOther {
		t.Fatalf("delete: %d", code)
	}
	if _, err := universes.Get(context.Background(), st.svc.Pool, id, ""); err != universes.ErrNotFound {
		t.Fatalf("game still there: %v", err)
	}

	entries, err := audit.List(context.Background(), st.svc.Pool, "", 20)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, e := range entries {
		seen[e.Action]++
	}
	if seen[audit.SettingSet] != 2 || seen[audit.GameDelete] != 1 {
		t.Fatalf("audit = %v", seen)
	}
}
