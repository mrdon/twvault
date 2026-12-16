package victory_test

import (
	"context"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/victory"
)

// addRival adds a computer rival to the game in slot.
func (g *game) addRival(slot int, name string) {
	g.t.Helper()
	if _, err := g.pool.Exec(context.Background(), `INSERT INTO universe_rivals (universe_id, slot, name, preset)
		VALUES ($1, $2, $3, 'merchant')`, g.id, slot, name); err != nil {
		g.t.Fatal(err)
	}
}

// Rivals race for the same wins: a census in their slice (no actor)
// measures them like any member, and one can win the game.
func TestRivalWins(t *testing.T) {
	g, p := newGame(t, money(1_000_000), 1)
	g.addRival(0, "Krell")
	g.count("", t0, map[string]trader{g.h[p[0]]: {credits: 100_000}, "Krell": {credits: 800_000}})
	var share float64
	if err := g.pool.QueryRow(context.Background(), `SELECT share FROM rival_victory_progress
		WHERE universe_id = $1 AND slot = 0 AND win = 'money'`, g.id).Scan(&share); err != nil {
		t.Fatal(err)
	}
	if share != 0.8 {
		t.Errorf("Krell's share = %v", share)
	}
	if bs := g.bulletins(); len(bs) != 1 || !strings.Contains(bs[0].Text, "Krell") {
		t.Fatalf("bulletins = %+v", bs)
	}
	g.count(p[0], t0.AddDate(0, 0, 1), map[string]trader{g.h[p[0]]: {credits: 100_000}, "Krell": {credits: 1_200_000}})
	if !g.ended() {
		t.Fatal("a rival at the target didn't win")
	}
	res, err := victory.GameResult(context.Background(), g.pool, g.id)
	if err != nil || res == nil || res.Winner != "Krell" || res.How != "won" {
		t.Fatalf("result = %+v %v", res, err)
	}
}

// On the end date a rival ahead of every player finishes ahead.
func TestRivalLeadsOnTheEndDate(t *testing.T) {
	g, p := newGame(t, money(10_000_000), 2)
	g.addRival(0, "Oro")
	g.count(p[0], t0, map[string]trader{g.h[p[0]]: {credits: 1_000_000}, g.h[p[1]]: {credits: 2_000_000},
		"Oro": {credits: 3_000_000}})
	if _, err := g.pool.Exec(context.Background(), `UPDATE universes SET days_played = (victory->>'days')::int,
			last_day = current_date - 1, last_day_ends = now() - interval '1 minute'
		WHERE id = $1`, g.id); err != nil {
		t.Fatal(err)
	}
	if _, err := g.ref.Settle(context.Background(), t0.AddDate(1, 0, 0)); err != nil {
		t.Fatal(err)
	}
	res, err := victory.GameResult(context.Background(), g.pool, g.id)
	if err != nil || res == nil || res.Winner != "Oro" || res.How != "won" || res.Win != "time" {
		t.Fatalf("result = %+v %v", res, err)
	}
}
