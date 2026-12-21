package web

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// A call holding the game reads as its player on while they play, and
// as "Saving…" once they've hung up and only its save (and the rivals)
// holds it: on the game page, My games, the play page and the page's
// status JSON, for the caller and for another member.
func TestGameSavingPhase(t *testing.T) {
	st := newSite(t)
	ctx := context.Background()
	owner := st.browser(t)
	zed := uniqueHandle()
	st.signInByEmail(t, owner, uniqueEmail(), zed)
	f := newGameForm("Saving " + uniqueHandle())
	f.Set("visibility", "public")
	code, game, _ := owner.post("/games", f)
	if code != http.StatusSeeOther {
		t.Fatalf("create: %d", code)
	}
	id := strings.TrimPrefix(game, "/games/")
	st.waitReady(t, id)
	other := st.browser(t)
	st.signInByEmail(t, other, uniqueEmail(), uniqueHandle())
	if code, _, _ := other.post(game+"/join", nil); code != http.StatusSeeOther {
		t.Fatalf("join: %d", code)
	}
	if _, err := st.svc.Pool.Exec(ctx, `INSERT INTO universe_turns (universe_id, user_id, token, expires_at)
		SELECT $1, id, gen_random_uuid(), now() + interval '5 minutes' FROM users WHERE handle = $2`, id, zed); err != nil {
		t.Fatal(err)
	}
	status := func(b *browser) bangProgress {
		t.Helper()
		_, _, body := b.get(game + "/status")
		var p bangProgress
		if err := json.Unmarshal([]byte(body), &p); err != nil {
			t.Fatalf("status %q: %v", body, err)
		}
		return p
	}
	check := func(what, body string, want, not []string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(body, w) {
				t.Errorf("%s lacks %q", what, w)
			}
		}
		for _, n := range not {
			if strings.Contains(body, n) {
				t.Errorf("%s has %q", what, n)
			}
		}
	}

	// Playing.
	_, _, body := owner.get(game)
	check("caller's game page, playing", body, []string{zed + " is on", "This game is open in another window.", "Play here"},
		[]string{"chip wait saving", "data-saving"})
	_, _, body = other.get(game)
	check("member's game page, playing", body, []string{zed + " is on", zed + " is playing."}, []string{"chip wait saving"})
	if p := status(other); !p.OnNow || p.Saving {
		t.Errorf("status while playing: %+v", p)
	}

	// Hung up; saving.
	if _, err := st.svc.Pool.Exec(ctx, `UPDATE universe_turns SET phase = 'saving' WHERE universe_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	saving := []string{`<span class="chip wait saving">Saving&hellip;</span>`, `data-saving="1"`}
	_, _, body = owner.get(game)
	check("caller's game page, saving", body, append(saving, "Saving your call."),
		[]string{zed + " is on", "another window"})
	_, _, body = other.get(game)
	check("member's game page, saving", body, append(saving, zed+"'s call is being saved."),
		[]string{zed + " is on", "is playing"})
	_, _, body = owner.get("/games")
	check("My games, saving", body, saving[:1], []string{zed + " is on"})
	_, _, body = other.get(game + "/play")
	check("member's play page, saving", body, []string{zed + "'s call is being saved."}, []string{" is on."})
	for _, b := range []*browser{owner, other} {
		if p := status(b); !p.OnNow || !p.Saving {
			t.Errorf("status while saving: %+v", p)
		}
	}

	// Free.
	if _, err := st.svc.Pool.Exec(ctx, `DELETE FROM universe_turns WHERE universe_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if p := status(other); p.OnNow || p.Saving {
		t.Errorf("status once free: %+v", p)
	}
}
