package web

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/tw103d/census"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// The stats show everyone's census, so they open only once the game is
// over, and only to its members.
func TestStatsPage(t *testing.T) {
	st := newSite(t)
	ctx := context.Background()
	owner, loc := st.readyGame(t, "public")
	id := strings.TrimPrefix(loc, "/games/")
	player := st.browser(t)
	st.signInByEmail(t, player, uniqueEmail(), uniqueHandle())
	player.post(loc+"/join", nil)
	onlooker := st.browser(t)
	st.signInByEmail(t, onlooker, uniqueEmail(), uniqueHandle())

	var ownerID, name string
	if err := st.pool.QueryRow(ctx, `SELECT m.user_id::text, m.trader_name FROM universe_members m
		JOIN universes u ON u.id = m.universe_id AND u.owner_id = m.user_id WHERE u.id = $1`, id).
		Scan(&ownerID, &name); err != nil {
		t.Fatal(err)
	}
	if _, err := st.pool.Exec(ctx, `UPDATE universes SET victory = '{"days": 30}' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	st.fakeCall(t, id, ownerID, 1)
	c := &census.Census{Day: 100, Players: []census.Player{{Index: 2, Name: name, BBSName: name, Credits: 1234,
		Experience: 77}}, Fighters: []census.Fighters{{Sector: 5, Count: 9, Owner: census.Owner{Player: 2}}}}
	ref := &victory.Referee{Pool: st.pool}
	if err := ref.Counted(ctx, victory.Count{UniverseID: id, UserID: ownerID, Census: c, At: time.Now()}); err != nil {
		t.Fatal(err)
	}

	// Live: refused, and no link.
	if code, _, _ := owner.get(loc + "/stats"); code != http.StatusForbidden {
		t.Errorf("live game's stats: %d", code)
	}
	if _, _, page := owner.get(loc); strings.Contains(page, loc+"/stats") {
		t.Error("a live game links its stats")
	}

	if _, err := st.pool.Exec(ctx, `INSERT INTO game_results (universe_id, winner_id, win, how, text)
		VALUES ($1, $2, 'experience', 'won', 'Over: won.')`, id, ownerID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.pool.Exec(ctx, `UPDATE universes SET ended_at = now() WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, _, page := owner.get(loc); !strings.Contains(page, `href="`+loc+`/stats"`) {
		t.Error("an ended game doesn't link its stats")
	}
	code, _, page := owner.get(loc + "/stats")
	if code != http.StatusOK {
		t.Fatalf("ended game's stats: %d", code)
	}
	for _, want := range []string{`<script type="application/json" id="stats-data">`, `"name":"` + name + `"`,
		`"key":"experience"`, `"values":[[77]]`, `"owners":[[5,0]]`, `"end_label":"` + name + ` wins, day 1"`,
		"stats-chart.js", "Territory over time", `<select id="s-stat"><option value="score">Score</option><option value="experience">Experience</option>`} {
		if !strings.Contains(page, want) {
			t.Errorf("stats page lacks %s", want)
		}
	}
	if code, _, _ := player.get(loc + "/stats"); code != http.StatusOK {
		t.Errorf("a member: %d", code)
	}
	if code, _, _ := onlooker.get(loc + "/stats"); code != http.StatusOK {
		t.Errorf("an onlooker of a public game, once it's over: %d", code)
	}
}
