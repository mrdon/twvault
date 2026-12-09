package web

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/tw103d/fixes"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// A rolling game made from the form: stored with its bank and refresh
// and the rolling-turns patch, summed up on the invite and in Browse
// games, and kept to midnight days.
func TestCreateRollingGame(t *testing.T) {
	st := newSite(t)
	ctx := context.Background()
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())

	_, _, body := owner.get("/games/new")
	if !strings.Contains(body, `<option value="classic" selected>`) {
		t.Error("a new game isn't classic by default")
	}
	// The choice survives picking a preset (app.js's link).
	_, _, body = owner.get("/games/new?preset=ww2&turn_mode=rolling&bank_days=3&grant_hours=4")
	for _, want := range []string{`<option value="rolling" selected>`, `<option value="3" selected>3 days`,
		`<option value="4" selected>Every 4 hours`} {
		if !strings.Contains(body, want) {
			t.Errorf("form after a preset lacks %s", want)
		}
	}

	f := newGameForm("Rolling " + uniqueHandle())
	f.Set("visibility", "public")
	f.Set("turn_mode", "rolling")
	f.Set("bank_days", "2")
	f.Set("grant_hours", "1")
	f["fix"] = []string{"negatives"}
	code, loc, _ := owner.post("/games", f)
	if code != http.StatusSeeOther {
		t.Fatalf("create: %d", code)
	}
	id := strings.TrimPrefix(loc, "/games/")
	st.waitReady(t, id)
	u, err := universes.Get(ctx, st.svc.Pool, id, "")
	if err != nil {
		t.Fatal(err)
	}
	want := universes.TurnMode{Mode: universes.TurnsRolling, BankDays: 2, GrantHours: 1}
	if u.Turns != want || !slices.Equal(u.Fixes, []string{"negatives", fixes.RollingTurns}) || u.DayEnds != universes.DayAtMidnight {
		t.Fatalf("stored turns %+v, fixes %v, day ends %s", u.Turns, u.Fixes, u.DayEnds)
	}

	// 250 a day is about 10 an hour.
	const line = "Rolling turns: 10/hour, bank 2 days"
	_, _, body = owner.get(loc)
	if !strings.Contains(body, line) || strings.Contains(body, `name="day_ends"`) || strings.Contains(body, ">Rolling turns</span>") {
		t.Error("game page: no turns line, or it offers other day ends, or lists the patch as a bug fix")
	}
	if code, _, _ := owner.post(loc+"/dayends", url.Values{"day_ends": {"all_done"}, "day_hours": {"24"}}); code != http.StatusBadRequest {
		t.Errorf("a rolling game's day set to end when everyone's done: %d", code)
	}
	if u, _ := universes.Get(ctx, st.svc.Pool, id, ""); u.DayEnds != universes.DayAtMidnight {
		t.Errorf("day ends %s", u.DayEnds)
	}
	if _, _, body := owner.get("/browse"); !strings.Contains(body, line) {
		t.Error("Browse games lacks the turns line")
	}
	owner.post(loc+"/invite", nil)
	_, _, body = owner.get(loc + "/edit")
	m := inviteRE.FindStringSubmatch(body)
	if m == nil {
		t.Fatal("no invite link")
	}
	guest := st.browser(t)
	st.signInByEmail(t, guest, uniqueEmail(), uniqueHandle())
	if _, _, body := guest.get("/join?t=" + m[1]); !strings.Contains(body, line) {
		t.Error("the invite lacks the turns line")
	}

	// Refused: a bank or refresh the form doesn't offer, and the patch
	// asked for as a bug fix.
	for _, bad := range []url.Values{
		{"turn_mode": {"rolling"}, "bank_days": {"5"}},
		{"turn_mode": {"rolling"}, "grant_hours": {"2"}},
		{"turn_mode": {"sometimes"}},
		{"fix": {fixes.RollingTurns}},
	} {
		f := newGameForm("Bad " + uniqueHandle())
		for k, v := range bad {
			f[k] = v
		}
		if code, _, _ := owner.post("/games", f); code != http.StatusBadRequest {
			t.Errorf("%v: %d", bad, code)
		}
	}
}

// A game whose day ends when everyone's done can't have rolling turns:
// the database refuses the mix however it comes.
func TestRollingRefusesAllDone(t *testing.T) {
	st := newSite(t)
	ctx := context.Background()
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())
	_, loc, _ := owner.post("/games", newGameForm("Quick "+uniqueHandle()))
	id := strings.TrimPrefix(loc, "/games/")
	if err := universes.SetDayEnds(ctx, st.svc.Pool, id, universes.DayAllDone, 24); err != nil {
		t.Fatal(err)
	}
	if _, err := st.svc.Pool.Exec(ctx, `UPDATE universes SET turn_mode = 'rolling' WHERE id = $1`, id); err == nil {
		t.Error("an all-done game was made rolling")
	}
}
