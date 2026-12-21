package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/universes"
)

// The creator makes the day end when everyone's done; once a turn has
// read the game's date, members see who the day waits on, and pressing
// Done for today ends it when they're the last.
func TestDayEndsSetting(t *testing.T) {
	st := newSite(t)
	ctx := context.Background()
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())
	f := newGameForm("Quick " + uniqueHandle())
	f.Set("visibility", "public")
	f.Set("day_ends", "midnight") // new games default to all_done; start from midnight to switch
	_, loc, _ := owner.post("/games", f)
	id := strings.TrimPrefix(loc, "/games/")
	st.waitReady(t, id)
	if _, _, body := owner.get(loc); !strings.Contains(body, "<dd>At midnight</dd>") || strings.Contains(body, "Done for today") {
		t.Fatal("a game made for midnight doesn't end its day then")
	}

	player := st.browser(t)
	st.signInByEmail(t, player, uniqueEmail(), uniqueHandle())
	player.post(loc+"/join", nil)
	if code, _, _ := player.post(loc+"/dayends", url.Values{"day_ends": {"all_done"}, "day_hours": {"24"}}); code != http.StatusForbidden {
		t.Errorf("a player changed when the day ends: %d", code)
	}
	if code, _, _ := owner.post(loc+"/dayends", url.Values{"day_ends": {"all_done"}, "day_hours": {"500"}}); code != http.StatusBadRequest {
		t.Errorf("a 500-hour deadline: %d", code)
	}
	if code, l, _ := owner.post(loc+"/dayends", url.Values{"day_ends": {"all_done"}, "day_hours": {"12"}}); code != http.StatusSeeOther || !strings.Contains(l, "ok=dayends") {
		t.Fatalf("set day ends: %d %s", code, l)
	}
	if _, _, body := owner.get(loc); !strings.Contains(body, "When every player is done, or after 12 hours") {
		t.Error("the game page doesn't say how the day ends")
	}

	// A turn reads the game's date (turns does this as it starts).
	if _, err := universes.DayFor(ctx, st.svc.Pool, id, time.Date(2026, 12, 5, 9, 0, 0, 0, time.Local)); err != nil {
		t.Fatal(err)
	}
	_, _, body := owner.get(loc)
	for _, want := range []string{"Saturday, December 5, 2026", "Waiting on:", "Done for today", `value="2026-12-05"`} {
		if !strings.Contains(body, want) {
			t.Errorf("game page lacks %q", want)
		}
	}
	done := func() url.Values { return url.Values{"day": {"2026-12-05"}} } // post adds each browser's CSRF token
	if code, l, _ := owner.post(loc+"/done", done()); code != http.StatusSeeOther || !strings.Contains(l, "ok=done") {
		t.Fatalf("owner done: %d %s", code, l)
	}
	if _, _, body := owner.get(loc); strings.Contains(body, `action="/games/`+id+`/done"`) {
		t.Error("owner still offered Done after pressing it")
	}
	if code, l, _ := player.post(loc+"/done", done()); code != http.StatusSeeOther || !strings.Contains(l, "ok=newday") {
		t.Fatalf("last player done: %d %s", code, l)
	}
	if _, _, body := player.get(loc); !strings.Contains(body, "Sunday, December 6, 2026") {
		t.Error("the new day isn't shown")
	}
	// A stale form from the day before doesn't end the new one.
	player.post(loc+"/done", done())
	if _, _, body := player.get(loc); !strings.Contains(body, "Done for today") {
		t.Error("a press for yesterday counted today")
	}
}

// A call a server restart paused is offered as Play here, which saves
// it as left and opens the play page; Done for today hangs it up too.
func TestPausedCall(t *testing.T) {
	st := newSite(t)
	ctx := context.Background()
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())
	_, loc, _ := owner.post("/games", newGameForm("Paused "+uniqueHandle()))
	id := strings.TrimPrefix(loc, "/games/")
	st.waitReady(t, id)
	pause := func() {
		t.Helper()
		if _, err := st.svc.Pool.Exec(ctx, `INSERT INTO universe_turns (universe_id, user_id, token, expires_at, suspended_at)
			SELECT $1, owner_id, gen_random_uuid(), now() + interval '10 minutes', now() FROM universes WHERE id = $1`, id); err != nil {
			t.Fatal(err)
		}
	}
	held := func() bool {
		t.Helper()
		var held bool
		if err := st.svc.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM universe_turns WHERE universe_id = $1)`, id).Scan(&held); err != nil {
			t.Fatal(err)
		}
		return held
	}
	pause()
	_, _, body := owner.get(loc)
	if !strings.Contains(body, "This game is open in another window.") || !strings.Contains(body, `action="/games/`+id+`/here"`) ||
		strings.Contains(body, "restart") {
		t.Fatal("a paused call isn't offered as Play here")
	}
	// The play page, opened straight, offers it too.
	if _, _, body := owner.get(loc + "/play"); !strings.Contains(body, `action="/games/`+id+`/here"`) {
		t.Error("the play page doesn't offer Play here for a paused call")
	}
	code, to, _ := owner.post(loc+"/here", nil)
	if code != http.StatusSeeOther || to != loc+"/play" || held() {
		t.Fatalf("play here: %d %q, still held: %v", code, to, held())
	}

	if _, err := universes.DayFor(ctx, st.svc.Pool, id, time.Date(2026, 12, 5, 9, 0, 0, 0, time.Local)); err != nil {
		t.Fatal(err)
	}
	pause()
	owner.post(loc+"/done", url.Values{"day": {"2026-12-05"}})
	if held() {
		t.Error("Done for today left the paused call holding the game")
	}
}

// Someone else's call isn't the viewer's to take over: Play here is
// only for their own.
func TestPlayHereOwnOnly(t *testing.T) {
	st := newSite(t)
	ctx := context.Background()
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())
	_, loc, _ := owner.post("/games", newGameForm("Here "+uniqueHandle()))
	id := strings.TrimPrefix(loc, "/games/")
	st.waitReady(t, id)
	// The owner's own call, live elsewhere.
	if _, err := st.svc.Pool.Exec(ctx, `INSERT INTO universe_turns (universe_id, user_id, token, expires_at)
		SELECT $1, owner_id, gen_random_uuid(), now() + interval '10 minutes' FROM universes WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, _, body := owner.get(loc); !strings.Contains(body, `action="/games/`+id+`/here"`) {
		t.Error("own call elsewhere isn't offered as Play here")
	}
	// A stranger sees no such button.
	other := st.browser(t)
	st.signInByEmail(t, other, uniqueEmail(), uniqueHandle())
	if _, _, body := other.get(loc); strings.Contains(body, "/here") {
		t.Error("a non-member was offered Play here")
	}
	if code, _, _ := other.post(loc+"/here", nil); code == http.StatusSeeOther {
		t.Error("a non-member's Play here went through")
	}
}
