package victory

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/twmp/internal/ending"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// The game page after the end (docs/victories.md, "After the end"): the
// podium, the race day by day, and the best moments (the web app's).
// It shows every trader's census, so like the stats it shows only once
// play has stopped (the web app's statsVisible).

// Place is one trader on the podium.
type Place struct {
	Place   int // 1, 2 or 3
	Name    string
	Initial string
	Rival   bool
	Preset  string // a rival's
	// Colour is the trader's place in the game's colours
	// (TraderColour), as on the stats page; Hex is that colour.
	Colour int
	Hex    string
	Rank   string
	Ship   string
	// Won: the winner of a won game; Ahead: the leader of a settled one.
	Won, Ahead bool
	WinLabel   string // their best win, "" when none
	Pct        int    // 0-100 toward it
	Worth      int64  // credits aboard, bank and treasuries
	Experience int64
	Planets    int
	// Citadels are the levels of their planets with citadels, highest
	// first, at the census of the result.
	Citadels []int
	// Score is their score at the result; Timed says the game was
	// decided by Time, so how close they came is their score (Pct: of
	// the winner's).
	Score int64
	Timed bool
}

// Finish is the game page's view of a game that is over.
type Finish struct {
	Facts  ending.Facts
	Podium []Place
	Race   *Race
	// Scores are the exact scores at the result, with their parts.
	Scores *ScoreTable
	// At is each day's last census, for dating moments (DayOf).
	At []time.Time
}

// DayOf is the game day something at t counts on; 0 when after every
// census.
func (e *Finish) DayOf(t time.Time) int { return DayAt(e.At, t) }

// FinishOf is the end of game universeID, ruled by r with result res; nil
// while it has no result. Ready its stats first (ReadyStats), so an
// older game's history is backfilled.
func FinishOf(ctx context.Context, db users.DB, universeID string, r *Rules, res *Result) (*Finish, error) {
	if res == nil {
		return nil, nil
	}
	tl, err := historyRows(ctx, db, universeID)
	if err != nil {
		return nil, err
	}
	order, err := TraderOrder(ctx, db, universeID)
	if err != nil {
		return nil, err
	}
	st := build(tl, order)
	st.mark(r, res)
	e := &Finish{Race: raceOf(tl, st, r), At: st.At, Scores: st.ScoreTable()}
	if e.Race != nil {
		if err := raceEvents(ctx, db, universeID, e.Race, st.At); err != nil {
			return nil, err
		}
	}
	f, ok, err := Facts(ctx, db, universeID)
	if err != nil || !ok {
		return e, err // a result from before the endings' facts: no podium
	}
	e.Facts = f
	presets, err := rivalPresets(ctx, db, universeID)
	if err != nil {
		return nil, err
	}
	e.Podium = podiumOf(f, st, citadelsAt(tl, res.At), presets)
	return e, nil
}

// podiumOf is the first three of the endings' order (the winner, then
// the settling's rule: furthest toward any win, the richest in a tie).
func podiumOf(f ending.Facts, st *Stats, cits map[string][]int, presets map[string]string) []Place {
	colour := map[string]int{}
	for i, t := range st.Traders {
		colour[strings.ToLower(t.Name)] = i
	}
	var out []Place
	for i, t := range f.Traders {
		if i == 3 {
			break
		}
		c, ok := colour[strings.ToLower(t.Name)]
		if !ok {
			c = len(st.Traders) + i
		}
		r, _ := utf8.DecodeRuneInString(t.Name)
		p := Place{Place: i + 1, Name: t.Name, Initial: string(unicode.ToUpper(r)), Rival: t.Rival,
			Colour: c % len(traderColours), Hex: TraderColour(c), Rank: t.Rank, Ship: t.Ship, WinLabel: t.WinLabel,
			Pct: t.Pct, Worth: t.Credits + t.Bank + t.Treasuries, Experience: t.Experience, Planets: t.Planets,
			Citadels: cits[strings.ToLower(t.Name)], Score: t.Score, Timed: f.Target.Win == string(Time)}
		if t.Rival {
			p.Preset = presets[t.Name]
		}
		if f.Winner != "" && strings.EqualFold(f.Winner, t.Name) {
			p.Won, p.Ahead = f.How == "won", f.How != "won"
			if p.Won {
				p.Pct = 100
			}
		}
		out = append(out, p)
	}
	return out
}

// citadelsAt are each trader's citadel levels, highest first, at the
// last census at or before the result (at), by lower-case name.
func citadelsAt(tl []statRow, at time.Time) map[string][]int {
	out := map[string][]int{}
	var row *statRow
	for i := range tl {
		if !tl[i].at.After(at) || row == nil {
			row = &tl[i]
		}
	}
	if row == nil {
		return out
	}
	for _, t := range row.traders {
		var lv []int
		for _, p := range t.Planets {
			if p[2] > 0 {
				lv = append(lv, p[2])
			}
		}
		slices.SortFunc(lv, func(a, b int) int { return cmp.Compare(b, a) })
		out[strings.ToLower(t.Name)] = lv
	}
	return out
}

// rivalPresets are the game's rivals' presets, by name.
func rivalPresets(ctx context.Context, db users.DB, universeID string) (map[string]string, error) {
	rows, err := db.Query(ctx, `SELECT name, preset FROM universe_rivals WHERE universe_id = $1`, universeID)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	var name, preset string
	_, err = pgx.ForEachRow(rows, []any{&name, &preset}, func() error {
		out[name] = preset
		return nil
	})
	return out, err
}
