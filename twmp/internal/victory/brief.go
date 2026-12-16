package victory

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/internal/tw103d/census"
	"github.com/mrdon/twvault/internal/tw103d/ships"
	"github.com/mrdon/twvault/twmp/internal/ending"
)

// The endings (package ending) tell of every trader at the result: the
// end of the game is the one time everyone may see everyone's census
// (CLAUDE.md, fog of war). A brief is a census's traders as the endings
// need them; each census keeps the latest (victory_briefs), since the
// end date's settling has no census of its own.

// briefTrader is one judged trader at a census.
type briefTrader struct {
	Name       string   `json:"name"`
	UserID     string   `json:"user_id,omitempty"`
	Rival      bool     `json:"rival,omitempty"`
	Slot       int      `json:"slot,omitempty"`
	Alignment  int      `json:"alignment"`
	ShipType   int      `json:"ship_type"`
	Experience int64    `json:"experience"`
	Credits    int64    `json:"credits"`
	Bank       int64    `json:"bank"`
	Treasuries int64    `json:"treasuries"`
	Planets    int      `json:"planets"`
	Bases      []string `json:"bases,omitempty"`
	Sectors    int      `json:"sectors"`
	// Score is their score at the census (score.go); nil in a brief
	// from before scores, or when the census history failed.
	Score *int64 `json:"score,omitempty"`
}

// briefOf are the members ms found in census c, in the order judged,
// with their scores from the census's history row hist.
func briefOf(c *census.Census, ms []member, r Rules, hist []histTrader) []briefTrader {
	scores := map[string]int64{}
	for _, h := range hist {
		if h.Score != nil {
			scores[strings.ToLower(h.Name)] = h.Score.Total
		}
	}
	each := 1
	if t, ok := r.Target(Area); ok && t.Fighters > 0 {
		each = t.Fighters
	}
	out := []briefTrader{}
	for _, m := range ms {
		p, ok := c.Player(m.handle)
		if !ok {
			continue
		}
		st := StandingOf(c, p)
		b := briefTrader{Name: m.handle, UserID: m.id, Rival: m.rival, Slot: m.slot, Alignment: p.Alignment,
			ShipType: p.ShipType, Experience: st.Experience, Credits: st.Credits, Bank: st.Bank,
			Treasuries: st.Treasuries, Planets: len(st.Citadels), Sectors: int(st.Guarded(each))}
		b.Bases = topBases(c, p.Index)
		if sc, ok := scores[strings.ToLower(m.handle)]; ok {
			b.Score = &sc
		}
		out = append(out, b)
	}
	return out
}

// topBases are the names of the trader's planets with the highest
// citadels, highest first, at most three.
func topBases(c *census.Census, index int) []string {
	mine := census.Owner{Player: index}
	var pl []census.Planet
	for _, p := range c.Planets {
		if p.Owner == mine {
			pl = append(pl, p)
		}
	}
	slices.SortStableFunc(pl, func(a, b census.Planet) int { return cmp.Compare(b.Citadel, a.Citadel) })
	var out []string
	for i := 0; i < len(pl) && i < 3; i++ {
		out = append(out, pl[i].Name)
	}
	return out
}

func saveBrief(ctx context.Context, tx pgx.Tx, universeID string, b []briefTrader) error {
	_, err := tx.Exec(ctx, `INSERT INTO victory_briefs (universe_id, brief) VALUES ($1, $2)
		ON CONFLICT (universe_id) DO UPDATE SET brief = EXCLUDED.brief, taken_at = now()`, universeID, b)
	return err
}

func loadBrief(ctx context.Context, tx pgx.Tx, universeID string) ([]briefTrader, error) {
	var b []briefTrader
	err := tx.QueryRow(ctx, `SELECT brief FROM victory_briefs WHERE universe_id = $1`, universeID).Scan(&b)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return b, err
}

// best is a trader's best progress at their last census.
type best struct {
	win   Win
	share float64
}

// bests are every member's and rival's best progress toward a win that
// is on, by user ID and by rival slot.
func bests(ctx context.Context, tx pgx.Tx, universeID string, r Rules) (map[string]best, map[int]best, error) {
	users, slots := map[string]best{}, map[int]best{}
	rows, err := tx.Query(ctx, `SELECT DISTINCT ON (user_id) user_id::text, win, share FROM victory_progress
		WHERE universe_id = $1 AND win = ANY($2) ORDER BY user_id, share DESC, win`, universeID, onWins(r))
	if err != nil {
		return nil, nil, err
	}
	var id, win string
	var share float64
	if _, err := pgx.ForEachRow(rows, []any{&id, &win, &share}, func() error {
		users[id] = best{Win(win), share}
		return nil
	}); err != nil {
		return nil, nil, err
	}
	rows, err = tx.Query(ctx, `SELECT DISTINCT ON (slot) slot, win, share FROM rival_victory_progress
		WHERE universe_id = $1 AND win = ANY($2) ORDER BY slot, share DESC, win`, universeID, onWins(r))
	if err != nil {
		return nil, nil, err
	}
	var slot int
	_, err = pgx.ForEachRow(rows, []any{&slot, &win, &share}, func() error {
		slots[slot] = best{Win(win), share}
		return nil
	})
	return users, slots, err
}

// result is a result to record, as factsOf needs it.
type result struct {
	how      string
	winnerID string // a member's user ID
	rival    string // or a rival's name
	win      Win
	share    float64
}

// factsOf are the endings' facts for result res of the game game (its
// name) on day: the winner first, then everyone else by how far they
// got, the richest first in a tie.
func factsOf(ctx context.Context, tx pgx.Tx, universeID, game string, day int, r Rules, res result,
	brief []briefTrader) (ending.Facts, error) {
	f := ending.Facts{V: 1, Game: game, Day: day, Days: r.Days, How: res.how}
	if r.Endless {
		f.Days = 0
	}
	f.Target = targetFacts(r, res.win)
	users, slots, err := bests(ctx, tx, universeID, r)
	if err != nil {
		return f, err
	}
	type ranked struct {
		t      ending.Trader
		share  float64
		wealth int64
		winner bool
	}
	timed := res.win == Time
	var top int64 // the highest score, which a Time result's bars measure against
	for _, b := range brief {
		top = max(top, timeScore(b))
	}
	var all []ranked
	for _, b := range brief {
		bs := users[b.UserID]
		if b.Rival {
			bs = slots[b.Slot]
		}
		winner := (res.winnerID != "" && b.UserID == res.winnerID) || (res.rival != "" && b.Rival && b.Name == res.rival)
		if winner && res.how == "won" {
			bs = best{res.win, 1}
		}
		t := ending.Trader{Name: b.Name, Rival: b.Rival, Alignment: b.Alignment, Ship: shipName(b.ShipType),
			Rank: rank(b.Alignment, b.Experience), Credits: b.Credits, Bank: b.Bank, Treasuries: b.Treasuries,
			Experience: b.Experience, Planets: b.Planets, Bases: b.Bases, Sectors: b.Sectors, Score: timeScore(b)}
		switch {
		case timed:
			// Time is won on score: everyone's how-close is theirs.
			bs = best{Time, 0}
			if top > 0 {
				bs.share = float64(t.Score) / float64(top)
			}
			pct := min(int(bs.share*100), 100)
			t.Win, t.WinLabel, t.Pct = string(Time), "Score "+Comma(t.Score), pct
			t.Note = "score " + Comma(t.Score)
		case bs.win != "":
			pct := min(int(bs.share*100), 100)
			t.Win, t.WinLabel, t.Pct = string(bs.win), bs.win.Label(), pct
			t.Note = targetFacts(r, bs.win).Desc + ": " + strconv.Itoa(pct) + "% of the way"
		}
		all = append(all, ranked{t, bs.share, b.Credits + b.Bank + b.Treasuries, winner})
	}
	slices.SortStableFunc(all, func(a, b ranked) int {
		switch {
		case a.winner != b.winner:
			if a.winner {
				return -1
			}
			return 1
		case timed && a.t.Score != b.t.Score:
			return cmp.Compare(b.t.Score, a.t.Score)
		case a.share != b.share:
			return cmp.Compare(b.share, a.share)
		}
		return cmp.Compare(b.wealth, a.wealth)
	})
	for _, a := range all {
		f.Traders = append(f.Traders, a.t)
		if a.winner {
			f.Winner, f.Rival = a.t.Name, a.t.Rival
		}
	}
	return f, nil
}

// targetFacts is win w's target in the game's rules, in the endings'
// words.
func targetFacts(r Rules, w Win) ending.Target {
	if w == Time {
		return ending.Target{Win: string(Time), Label: TimeLabel, Amount: int64(r.Days),
			Desc: "the highest score after " + days(r.Days), Hold: "when time runs out"}
	}
	t, _ := r.Target(w)
	out := ending.Target{Win: string(w), Label: w.Label(), Amount: t.Amount, Level: t.Level, Each: t.Fighters,
		HoldDays: t.Hold, Hold: "at a census"}
	if c, ok := Lookup(w); ok {
		out.Desc = c.Describe(t)
	}
	if t.Hold > 0 {
		out.Hold = "held " + days(t.Hold)
	}
	return out
}

// shipName is a ship class's stock name, "" when unknown.
func shipName(class int) string {
	if class < 0 || class >= len(ships.StockNames) {
		return ""
	}
	return ships.StockNames[class]
}

// rank is the title the game gives a trader of this alignment and
// experience (twdata.Player.Rank).
func rank(alignment int, exp int64) string {
	return ending.Rank(alignment, exp)
}

// Facts are the endings' facts of the game's result; ok is false when
// the game has none (or one recorded before endings were kept).
func Facts(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, universeID string) (ending.Facts, bool, error) {
	var raw []byte
	err := db.QueryRow(ctx, `SELECT ending FROM game_results WHERE universe_id = $1`, universeID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && raw == nil {
		return ending.Facts{}, false, nil
	}
	if err != nil {
		return ending.Facts{}, false, err
	}
	var f ending.Facts
	if err := json.Unmarshal(raw, &f); err != nil {
		return f, false, err
	}
	return f, true, nil
}
