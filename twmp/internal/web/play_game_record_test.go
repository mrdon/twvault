package web

import (
	"context"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/news"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// The helper's game record is what the game's pages show a member: its
// win rules and day, the rankings, the Daily Journal and the Daily
// Log, with the member a bulletin is about found by their trader name.
func TestGameRecordIsThePagesOwn(t *testing.T) {
	st := newSite(t)
	b := st.browser(t)
	st.signInByEmail(t, b, uniqueEmail(), uniqueHandle())
	f := newGameForm("Record " + uniqueHandle())
	f.Set("length", "7")
	f.Set("win_time", "1")
	f.Set("targets_for", "7:250")
	f.Set("win_money", "1")
	f.Set("amount_money", "1000")
	f.Set("hold_money", "0")
	_, loc, _ := b.post("/games", f)
	id := strings.TrimPrefix(loc, "/games/")
	st.waitReady(t, id)
	ctx := context.Background()
	var userID, trader string
	if err := st.pool.QueryRow(ctx, `SELECT user_id::text, trader_name FROM universe_members WHERE universe_id = $1`,
		id).Scan(&userID, &trader); err != nil {
		t.Fatal(err)
	}
	if _, err := st.pool.Exec(ctx, `INSERT INTO game_bulletins (universe_id, user_id, win, kind, text)
		VALUES ($1, $2, 'money', 'warn', 'Galactic Bank auditors report a fortune nearing 1,000 credits.')`, id, userID); err != nil {
		t.Fatal(err)
	}
	exp := 40
	if err := news.SaveStandings(ctx, st.pool, id, userID, []events.Ranked{{Rank: 1, Name: trader, Experience: &exp}}); err != nil {
		t.Fatal(err)
	}
	if _, err := news.SaveNews(ctx, st.pool, id, []events.News{{Kind: "lost", Who: "Zed", Date: "12/03/38", Text: "Zed lost a ship"}}); err != nil {
		t.Fatal(err)
	}

	g, err := st.srv.gameRecord(id, userID)(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if g.Rules == nil || g.Rules.Days != 7 || len(g.Rules.Targets) != 1 || g.Rules.Targets[0].Win != victory.Money ||
		g.Day < 1 || g.Over || g.Result != nil || g.You != trader {
		t.Fatalf("record %+v", g)
	}
	if len(g.Rankings) != 1 || g.Rankings[0].Name != trader || g.RankedAt.IsZero() {
		t.Errorf("rankings %+v", g.Rankings)
	}
	if len(g.Bulletins) != 1 || g.Bulletins[0].Who != trader || g.Bulletins[0].Kind != "warn" || g.Bulletins[0].Win != "money" {
		t.Errorf("bulletins %+v", g.Bulletins)
	}
	if len(g.News) != 1 || g.News[0].Kind != "lost" || g.News[0].Who != "Zed" {
		t.Errorf("news %+v", g.News)
	}
}
