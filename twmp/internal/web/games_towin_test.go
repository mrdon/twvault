package web

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/victory"
)

// towinGame is a ready public game with the default wins (planet
// bases, experience, area) and a second member, and their user IDs
// and trader names.
func (st *site) towinGame(t *testing.T) (owner, other *browser, loc, id, ownerID, otherID, ownerName, otherName string) {
	t.Helper()
	owner, loc = st.winsGame(t, "public")
	id = strings.TrimPrefix(loc, "/games/")
	other = st.browser(t)
	st.signInByEmail(t, other, uniqueEmail(), uniqueHandle())
	if code, _, _ := other.post(loc+"/join", nil); code != http.StatusSeeOther {
		t.Fatalf("join: %d", code)
	}
	rows, err := st.pool.Query(context.Background(), `SELECT user_id::text, trader_name FROM universe_members
		WHERE universe_id = $1 ORDER BY joined_at`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var ids, names []string
	for rows.Next() {
		var i, n string
		if err := rows.Scan(&i, &n); err != nil {
			t.Fatal(err)
		}
		ids, names = append(ids, i), append(names, n)
	}
	if len(ids) != 2 {
		t.Fatalf("members: %v", ids)
	}
	return owner, other, loc, id, ids[0], ids[1], names[0], names[1]
}

// winsGame is a ready game with the default wins of a 30-day game.
func (st *site) winsGame(t *testing.T, visibility string) (*browser, string) {
	t.Helper()
	owner, loc := st.readyGame(t, visibility)
	rules, err := json.Marshal(victory.Defaults(30, 250))
	if err != nil {
		t.Fatal(err)
	}
	st.exec(t, `UPDATE universes SET victory = $2 WHERE id = $1`, strings.TrimPrefix(loc, "/games/"), rules)
	return owner, loc
}

func (st *site) exec(t *testing.T, q string, args ...any) {
	t.Helper()
	if _, err := st.pool.Exec(context.Background(), q, args...); err != nil {
		t.Fatal(err)
	}
}

// A member sees their own standing toward each win: where they are,
// the hold, their place in the game's own rankings and the public
// bulletins. Never another member's numbers.
func TestToWinShowsMyStanding(t *testing.T) {
	st := newSite(t)
	owner, other, loc, id, ownerID, otherID, ownerName, otherName := st.towinGame(t)
	measured := time.Now().Add(-2 * time.Hour)
	since := measured.Add(-24 * time.Hour).UTC().Format(time.RFC3339)
	progress := `INSERT INTO victory_progress (universe_id, user_id, win, share, value, state, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`
	// The owner's: 2 of 3 planets at the level, a day held of 2; 11,240
	// points; 183 sectors guarded.
	st.exec(t, progress, id, ownerID, "bases", 0.8, 2, `{"since":"`+since+`"}`, measured)
	st.exec(t, progress, id, ownerID, "experience", 11240.0/26000, 11240, `{}`, measured)
	st.exec(t, progress, id, ownerID, "area", 0.244, 183, `{}`, measured)
	// The other member's, which the owner must never see.
	st.exec(t, progress, id, otherID, "experience", 0.9, 23_456, `{"warned":true}`, measured)
	st.exec(t, progress, id, otherID, "area", 0.5, 375, `{}`, measured)
	st.exec(t, `INSERT INTO game_standings (universe_id, user_id, traders, taken_at) VALUES ($1, $2, $3, $4)`, id, otherID,
		`[{"rank":1,"name":"`+otherName+`","experience":23456},{"rank":2,"name":"`+ownerName+`","experience":11240},
		{"rank":3,"name":"Krell","experience":100}]`, measured)
	st.exec(t, `INSERT INTO game_bulletins (universe_id, user_id, win, kind, text) VALUES ($1, $2, 'experience', 'warn', $3)`,
		id, otherID, "Federation records show "+otherName+" closing in on 26,000 experience points.")

	_, _, body := owner.get(loc)
	for _, want := range []string{
		"You: 2 of 3 planets with level 4 citadels &middot; held 1 of 2 days",
		"You: 11,240 of 26,000 experience points",
		"You: 183 of 750 sectors (18% of 75%), at least 50 fighters in each &middot; held 0 of 2 days",
		`value="43"`, // 11,240 of 26,000
		"#2 of 3 traders in the game&#39;s rankings",
		otherName + " closing in on 26,000 experience points.",
		"Measured at the end of the last call, 2 hours ago.",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("owner's tab lacks %q", want)
		}
	}
	// Fog of war: the other member's numbers appear nowhere but in the
	// game's own rankings, which list experience for anyone to see.
	for _, never := range []string{"23,456", "375 of", "50%"} {
		if strings.Contains(body, never) {
			t.Errorf("owner sees another member's %q", never)
		}
	}
	// The other member sees theirs: no bases measured yet.
	_, _, body = other.get(loc)
	if !strings.Contains(body, "You: 23,456 of 26,000 experience points") || !strings.Contains(body, "#1 of 3") ||
		strings.Contains(body, "11,240") || strings.Contains(body, "183 of") {
		t.Error("other member's tab is wrong")
	}
}

// Before the referee's first census a member is told when it comes.
func TestToWinBeforeTheFirstCensus(t *testing.T) {
	st := newSite(t)
	owner, loc := st.winsGame(t, "invite")
	_, _, body := owner.get(loc)
	if !strings.Contains(body, "Measured after your first call.") || !strings.Contains(body, `class="mywins"`) {
		t.Error("no first-call line")
	}
	if strings.Contains(body, "<progress max=\"100\"") || !strings.Contains(body, "You: no score yet &middot; 30 days left") {
		t.Error("progress shown before any census")
	}
}

// Someone not in the game sees the rules only; an ended game shows how
// it ended, and no member's standing.
func TestToWinRulesOnlyForOthersAndAfterTheEnd(t *testing.T) {
	st := newSite(t)
	owner, _, loc, id, ownerID, _, _, _ := st.towinGame(t)
	st.exec(t, `INSERT INTO victory_progress (universe_id, user_id, win, share, value) VALUES ($1, $2, 'experience', 0.5, 13000)`,
		id, ownerID)
	stranger := st.browser(t)
	st.signInByEmail(t, stranger, uniqueEmail(), uniqueHandle())
	for _, b := range []*browser{stranger, st.browser(t)} { // signed in, and out
		code, _, body := b.get(loc)
		if code != 200 || !strings.Contains(body, "Most experience: 26,000 experience points, held 1 day") ||
			strings.Contains(body, "mywins") || strings.Contains(body, "13,000") {
			t.Errorf("stranger's tab isn't the rules alone: %d", code)
		}
	}
	st.exec(t, `INSERT INTO game_results (universe_id, win, how, text) VALUES ($1, 'experience', 'won', 'Zed wins by Most experience: 26,000 experience points.')`, id)
	st.exec(t, `UPDATE universes SET ended_at = now() WHERE id = $1`, id)
	_, _, body := owner.get(loc)
	if !strings.Contains(body, "Zed wins by Most experience") || strings.Contains(body, "mywins") ||
		strings.Contains(body, "13,000") {
		t.Error("ended game's tab isn't the result and rules")
	}
}

// The Score tab: anyone who can see the game sees the published score,
// totals only, rounded and as of a day; the member's Time line reads it.
func TestScoreTabLive(t *testing.T) {
	st := newSite(t)
	owner, loc := st.winsGame(t, "public")
	id := strings.TrimPrefix(loc, "/games/")
	_, _, body := owner.get(loc)
	if !strings.Contains(body, `id="lt-score"`) || !strings.Contains(body, "No score yet.") {
		t.Fatal("no Score tab before a score")
	}
	var name string
	if err := st.pool.QueryRow(context.Background(), `SELECT trader_name FROM universe_members WHERE universe_id = $1`,
		id).Scan(&name); err != nil {
		t.Fatal(err)
	}
	st.exec(t, `INSERT INTO game_scores (universe_id, day, game_date, seq, scores) VALUES ($1, 3, 103, 0, $2)`, id,
		`[{"name": "`+name+`", "score": 1200}, {"name": "Oro", "rival": true, "score": 1500}]`)
	onlooker := st.browser(t)
	st.signInByEmail(t, onlooker, uniqueEmail(), uniqueHandle())
	for _, b := range []*browser{owner, onlooker, st.browser(t)} { // the last signed out
		_, _, body = b.get(loc)
		for _, want := range []string{`<table class="t scores">`, `<td>1</td><td>Oro <span class="dim">(bot)</span></td><td class="num">1,500</td>`,
			`<td>2</td><td>` + name + `</td><td class="num">1,200</td>`, "As of day 3. Updated once a day."} {
			if !strings.Contains(body, want) {
				t.Errorf("score tab lacks %s", want)
			}
		}
		// Totals only while live: no parts.
		if strings.Contains(body, "Citadel levels") || strings.Contains(body, "Exact scores") {
			t.Error("parts shown while live")
		}
	}
	_, _, body = owner.get(loc)
	if !strings.Contains(body, "You: score 1,200 · #2 &middot; 30 days left") {
		t.Error("no Time line on To win")
	}
}
