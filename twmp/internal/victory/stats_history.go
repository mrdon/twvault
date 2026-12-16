package victory

import (
	"context"
	"encoding/json"

	"github.com/mrdon/twvault/internal/tw103d/census"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// The end-of-game stats' history (docs/victories.md, "Stats"): at every
// census it takes, the referee keeps every trader's numbers, players and
// rivals alike, in census_history, keyed by the save the census was
// taken at: the page follows the current timeline (stats_lineage.go),
// so what a load undoes is left out. The census reads
// everyone, so the history is shown only once the game is over
// (stats.go); never while it is live.

// histTrader is one trader at one census, as census_history keeps it.
type histTrader struct {
	Index int    `json:"i"`    // the record number: what they own is owned by it
	Name  string `json:"name"` // the BBS name: the member's handle or the rival's name
	Exp   int64  `json:"exp"`
	Align int    `json:"align"`
	Worth int64  `json:"worth"` // credits aboard, bank, own planets' treasuries
	Figs  int64  `json:"figs"`  // fighters deployed, all modes, their own
	Held  int    `json:"held"`  // sectors with their fighters
	// Planets they own: [number, sector, citadel level].
	Planets  [][3]int `json:"planets"`
	BlownUp  int      `json:"blown"`
	KilledBy int      `json:"killed_by,omitempty"`
}

// histOf is census c's history row: every trader, and the sectors
// with a trader's own fighters as [sector, record number].
func histOf(c *census.Census, recs []census.Record) ([]histTrader, [][2]int) {
	byIndex := map[int]census.Record{}
	for _, r := range recs {
		byIndex[r.Index] = r
	}
	out := make([]histTrader, 0, len(c.Players))
	for _, p := range c.Players {
		st := StandingOf(c, p)
		h := histTrader{Index: p.Index, Name: p.BBSName, Exp: st.Experience, Worth: st.Wealth(),
			Held: len(st.Fighters), Planets: [][3]int{}}
		if h.Name == "" {
			h.Name = p.Name
		}
		for _, n := range st.Fighters {
			h.Figs += int64(n)
		}
		mine := census.Owner{Player: p.Index}
		for _, pl := range c.Planets {
			if pl.Owner == mine {
				h.Planets = append(h.Planets, [3]int{pl.Number, pl.Sector, pl.Citadel})
			}
		}
		if r, ok := byIndex[p.Index]; ok {
			h.Align, h.BlownUp, h.KilledBy = r.Alignment, r.BlownUp, r.KilledBy
		}
		out = append(out, h)
	}
	terr := [][2]int{}
	for _, f := range c.Fighters {
		if f.Owner.Player > 0 && f.Count > 0 {
			terr = append(terr, [2]int{f.Sector, f.Owner.Player})
		}
	}
	return out, terr
}

// recordHistory keeps census c of universe universeID, taken at save
// seq.
func recordHistory(ctx context.Context, db users.DB, universeID string, seq int, c *census.Census,
	recs []census.Record, backfilled bool) error {
	traders, terr := histOf(c, recs)
	tj, err := json.Marshal(traders)
	if err != nil {
		return err
	}
	ej, err := json.Marshal(terr)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `INSERT INTO census_history (universe_id, seq, game_date, backfilled, traders, territory)
		VALUES ($1, $2, $3, $4, $5, $6)`, universeID, seq, c.Day, backfilled, tj, ej)
	return err
}
