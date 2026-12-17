package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/ending"
)

// endingGame is a public game won by its owner, waiting for the
// owner's choice, with a second member and an outsider: the endings'
// facts as the referee keeps them.
func endingGame(t *testing.T) (st *site, loc string, owner, member, outsider *browser, ownerName, memberName string) {
	t.Helper()
	st = newSite(t)
	owner, member, outsider = st.browser(t), st.browser(t), st.browser(t)
	ownerName, memberName = uniqueHandle(), uniqueHandle()
	st.signInByEmail(t, owner, uniqueEmail(), ownerName)
	st.signInByEmail(t, member, uniqueEmail(), memberName)
	st.signInByEmail(t, outsider, uniqueEmail(), uniqueHandle())
	f := newGameForm("Won " + uniqueHandle())
	f.Set("visibility", "public")
	f.Set("length", "30")
	f.Set("win_time", "1")
	f.Set("targets_for", "30:250")
	f.Set("win_bases", "1")
	f.Set("amount_bases", "3")
	f.Set("level_bases", "4")
	f.Set("hold_bases", "2")
	_, loc, _ = owner.post("/games", f)
	id := strings.TrimPrefix(loc, "/games/")
	st.waitReady(t, id)
	if code, _, _ := member.post(loc+"/join", nil); code != http.StatusSeeOther {
		t.Fatalf("join: %d", code)
	}
	facts := ending.Sample("bases", "good")
	facts.Winner = ownerName
	facts.Traders[0].Name = ownerName
	facts.Traders[1].Name = memberName
	raw, _ := json.Marshal(facts)
	ctx := context.Background()
	if _, err := st.svc.Pool.Exec(ctx, `INSERT INTO game_results (universe_id, winner_id, win, how, text, day, ending)
		SELECT $1, owner_id, 'bases', 'won', $2, 27, $3 FROM universes WHERE id = $1`, id,
		ownerName+" wins by Planet bases.", raw); err != nil {
		t.Fatal(err)
	}
	return st, loc, owner, member, outsider, ownerName, memberName
}

func TestResultChoice(t *testing.T) {
	_, loc, owner, member, outsider, _, _ := endingGame(t)
	// The owner may keep playing; the game is already over, so there is
	// nothing to end. A member is told it's over.
	_, _, body := owner.get(loc)
	if !strings.Contains(body, `name="choice" value="keep"`) || strings.Contains(body, `name="choice" value="end"`) {
		t.Error("the owner isn't offered just Keep playing")
	}
	_, _, body = member.get(loc)
	if strings.Contains(body, `name="choice"`) || !strings.Contains(body, ">Game over<") {
		t.Error("a member's page doesn't say the game is over")
	}
	// Nobody may play meanwhile.
	if code, _, body := member.get(loc + "/play"); code != http.StatusConflict || !strings.Contains(body, "This game is over.") {
		t.Errorf("play while undecided: %d", code)
	}
	// Only the owner chooses, with the form's token.
	keep := func() url.Values { return url.Values{"choice": {"keep"}} }
	for _, b := range []*browser{member, outsider} {
		if code, _, _ := b.post(loc+"/choice", keep()); code == http.StatusSeeOther {
			t.Error("a non-owner chose")
		}
	}
	if code, _, _ := owner.post(loc+"/choice", keep()); code != http.StatusSeeOther {
		t.Fatalf("keep: %d", code)
	}
	_, _, body = member.get(loc)
	if strings.Contains(body, `id="choice"`) || !strings.Contains(body, "The game plays on") {
		t.Error("the page after keep")
	}
	if code, _, _ := owner.post(loc+"/choice", keep()); code != http.StatusConflict {
		t.Errorf("kept twice: %d", code)
	}
	// A game played on can still be ended, by its owner.
	if _, _, body = owner.get(loc); !strings.Contains(body, `name="choice" value="end"`) {
		t.Error("no End the game for a game played on")
	}
	if code, _, _ := owner.post(loc+"/choice", url.Values{"choice": {"end"}}); code != http.StatusSeeOther {
		t.Errorf("end after keep: %d", code)
	}
	if code, _, _ := member.get(loc + "/play"); code == http.StatusOK {
		t.Error("played an ended game")
	}
}

func TestEndingAccess(t *testing.T) {
	_, loc, owner, member, outsider, _, memberName := endingGame(t)
	// Members are sent to it once by themselves; after watching, the
	// button stays.
	_, _, body := member.get(loc)
	if !strings.Contains(body, `id="see-ending" href="`+loc+`/ending" data-auto="1"`) {
		t.Fatal("no auto-playing ending for a member")
	}
	if code, _, _ := outsider.get(loc + "/ending.json"); code != http.StatusForbidden {
		t.Errorf("outsider: %d", code)
	}
	if code, _, body := member.get(loc + "/ending"); code != http.StatusOK || !strings.Contains(body, `data-src="`+loc+`/ending.json"`) {
		t.Errorf("ending page: %d", code)
	}
	movie := func(b *browser) string {
		code, _, body := b.get(loc + "/ending.json")
		var m ending.Movie
		if code != http.StatusOK || json.Unmarshal([]byte(body), &m) != nil || len(m.Chunks) == 0 || m.Marks["final"] == 0 {
			t.Fatalf("ending.json: %d", code)
		}
		var all []byte
		for _, c := range m.Chunks {
			all = append(all, c.D...)
		}
		return string(all)
	}
	// The winner gets the victory; everyone else Signal lost.
	if m := movie(owner); !strings.Contains(m, "FEDERATION") || strings.Contains(m, "NO CARRIER") {
		t.Error("the winner's ending isn't the victory")
	}
	if m := movie(member); !strings.Contains(m, "NO CARRIER") || !strings.Contains(m, "Your finish") {
		t.Error("another member's ending isn't Signal lost")
	}
	_, _, body = member.get(loc)
	if !strings.Contains(body, `id="see-ending"`) || strings.Contains(body, `data-auto`) {
		t.Error("seen, it still plays by itself (or the button went)")
	}
	_ = memberName
}
