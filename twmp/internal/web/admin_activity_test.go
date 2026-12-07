package web

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestAdminActivity(t *testing.T) {
	st := newSite(t)
	player, game := st.readyGame(t, "invite")
	id := strings.TrimPrefix(game, "/games/")
	ctx, db := context.Background(), st.svc.Pool
	var userID, handle, gameName string
	if err := db.QueryRow(ctx, `SELECT m.user_id::text, u.handle, g.name FROM universe_members m
		JOIN users u ON u.id = m.user_id JOIN universes g ON g.id = m.universe_id WHERE m.universe_id = $1`, id).
		Scan(&userID, &handle, &gameName); err != nil {
		t.Fatal(err)
	}
	// Two calls: one logged before the detail columns, one with them
	// (now, so it is among the newest 50 in a shared test database).
	if _, err := db.Exec(ctx, `INSERT INTO universe_turn_log (universe_id, user_id, ended_at, started_at, turns_used, helper)
		VALUES ($1, $2, now() - interval '2 days', NULL, NULL, NULL),
		       ($1, $2, now(), now() - interval '25 minutes', 17, 'kelvin')`, id, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO universe_turns (universe_id, user_id, token, expires_at)
		VALUES ($1, $2, gen_random_uuid(), now() + interval '1 minute')`, id, userID); err != nil {
		t.Fatal(err)
	}

	if code, _, _ := player.get("/admin/activity"); code != http.StatusForbidden {
		t.Fatalf("non-admin: %d", code)
	}
	admin := st.browser(t)
	email := uniqueEmail()
	st.signInByEmail(t, admin, email, uniqueHandle())
	grantAdmin(t, st, email)
	code, _, body := admin.get("/admin/activity")
	if code != 200 {
		t.Fatalf("activity: %d", code)
	}
	for _, want := range []string{handle, gameName, "/admin/users/" + userID, game, "Kelvin Helper", "Not recorded",
		"25m 00s", ">17<", `class="barchart"`, "since "} {
		if !strings.Contains(body, want) {
			t.Errorf("activity page lacks %q", want)
		}
	}
	if _, _, body := admin.get("/admin"); !strings.Contains(body, "/admin/activity") {
		t.Error("dashboard doesn't link to activity")
	}
}
