package victory

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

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
	// Strong is the sectors with at least ScoreFighters of them, as
	// the score counts them; rows from before it lack it.
	Strong int `json:"strong,omitempty"`
	// Planets they own: [number, sector, citadel level].
	Planets [][3]int `json:"planets"`
	// Colonists are on those planets, in 1,000s (census.Planet);
	// rows from before they were kept lack them.
	Colonists int64 `json:"colonists,omitempty"`
	BlownUp   int   `json:"blown"`
	// ShipKills is the ship's own kill count (census.Player), and
	// Aliens the alien ships destroyed so far (scoreTraders); rows
	// from before they were kept lack them.
	ShipKills int   `json:"ship_kills,omitempty"`
	Aliens    int64 `json:"aliens,omitempty"`
	KilledBy  int   `json:"killed_by,omitempty"`
	// Prog is their share of each win that was on, as the referee
	// measured it at this census (Measure): the race chart on the game
	// page after the end. Rows from before it was kept lack it, and the
	// chart works it out from the numbers above (raceShare).
	Prog map[Win]float64 `json:"prog,omitempty"`
	// Kills are the other traders' ships they destroyed so far, all
	// game, counted along the timeline (credit), and Score their score
	// (score.go). Rows from before scores were kept lack both.
	Kills int64   `json:"kills,omitempty"`
	Score *Scored `json:"score,omitempty"`
}

// strong is h's sectors with ScoreFighters. A row from before they
// were kept (Strong 0) counts every sector when its fighters average
// ScoreFighters a sector, as race.go measures them; in a newer row an
// average that high means a stack of them, so Strong isn't 0.
func (h histTrader) strong() int {
	if h.Strong == 0 && h.Held > 0 && h.Figs/int64(h.Held) >= ScoreFighters {
		return h.Held
	}
	return h.Strong
}

// histOf is census c's history row: every trader, and the sectors
// with a trader's own fighters as [sector, record number]; each
// trader's share of every win on in r (nil: none).
func histOf(c *census.Census, recs []census.Record, r *Rules) ([]histTrader, [][2]int) {
	byIndex := map[int]census.Record{}
	for _, r := range recs {
		byIndex[r.Index] = r
	}
	out := make([]histTrader, 0, len(c.Players))
	for _, p := range c.Players {
		st := StandingOf(c, p)
		h := histTrader{Index: p.Index, Name: p.BBSName, Exp: st.Experience, Worth: st.Wealth(),
			Held: len(st.Fighters), Planets: [][3]int{}, ShipKills: p.ShipKills}
		if h.Name == "" {
			h.Name = p.Name
		}
		for _, n := range st.Fighters {
			h.Figs += int64(n)
		}
		h.Strong = int(st.Guarded(ScoreFighters))
		mine := census.Owner{Player: p.Index}
		for _, pl := range c.Planets {
			if pl.Owner == mine {
				h.Planets = append(h.Planets, [3]int{pl.Number, pl.Sector, pl.Citadel})
				h.Colonists += int64(pl.Colonists)
			}
		}
		if rec, ok := byIndex[p.Index]; ok {
			h.Align, h.BlownUp, h.KilledBy = rec.Alignment, rec.BlownUp, rec.KilledBy
		}
		if r != nil && len(r.Targets) > 0 {
			h.Prog = map[Win]float64{}
			for _, t := range r.Targets {
				h.Prog[t.Win] = Measure(t, st).Share
			}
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

// recordHistory keeps census c of universe universeID, ruled by r,
// taken at save seq.
func recordHistory(ctx context.Context, db users.DB, universeID string, seq int, c *census.Census,
	recs []census.Record, r *Rules, backfilled bool) ([]histTrader, error) {
	traders, terr := histOf(c, recs, r)
	prev, err := previousTraders(ctx, db, universeID, seq)
	if err != nil {
		return nil, err
	}
	scoreTraders(traders, prev)
	tj, err := json.Marshal(traders)
	if err != nil {
		return nil, err
	}
	ej, err := json.Marshal(terr)
	if err != nil {
		return nil, err
	}
	_, err = db.Exec(ctx, `INSERT INTO census_history (universe_id, seq, game_date, backfilled, traders, territory)
		VALUES ($1, $2, $3, $4, $5, $6)`, universeID, seq, c.Day, backfilled, tj, ej)
	return traders, err
}

// scoreTraders scores the traders of a census, the one before it on
// the timeline being prev (nil: none): a kill is a trader's times
// destroyed rising with the record's KilledBy naming another trader,
// as the stats count them (credit).
func scoreTraders(traders, prev []histTrader) {
	was := map[int]histTrader{}
	for _, p := range prev {
		was[p.Index] = p
	}
	kills := map[int]int64{} // record number -> kills so far
	for _, p := range prev {
		kills[p.Index] = p.Kills
	}
	// A trader new to a record number starts again (the game reused it).
	for _, t := range traders {
		if p, ok := was[t.Index]; ok && !strings.EqualFold(p.Name, t.Name) {
			kills[t.Index] = 0
			delete(was, t.Index)
		}
	}
	gained := map[int]int64{} // record number -> traders' ships destroyed since prev
	for _, t := range traders {
		if p, ok := was[t.Index]; ok {
			if k, n := credit(p.BlownUp, t); n > 0 {
				kills[k] += int64(n)
				gained[k] += int64(n)
			}
		}
	}
	for i := range traders {
		t := &traders[i]
		t.Kills = kills[t.Index]
		// Aliens: what the ship's count rose by, less the traders'
		// ships among it. A new ship counts from 0, and kills by a ship
		// traded in since prev are lost: it undercounts, never over.
		if p, ok := was[t.Index]; ok {
			t.Aliens = p.Aliens
			rise := int64(t.ShipKills - p.ShipKills)
			if t.ShipKills < p.ShipKills {
				rise = int64(t.ShipKills)
			}
			t.Aliens += max(rise-gained[t.Index], 0)
		}
		s := ScoreOf(scoreInputOf(*t, t.Kills))
		t.Score = &s
	}
}

// credit is who destroyed t's ship since it had been destroyed was
// times, by record number, and how often; 0 for nobody (aliens, mines,
// its own doing, or no change).
func credit(was int, t histTrader) (int, int) {
	if t.BlownUp > was && t.KilledBy > 0 && t.KilledBy != t.Index {
		return t.KilledBy, t.BlownUp - was
	}
	return 0, 0
}

// previousTraders are the traders of the census before one at save seq
// on the game's timeline (the latest at or before it), with their kills
// so far; nil when there is none. A row from before scores were kept
// has no kills: they are counted along the whole timeline then, once.
func previousTraders(ctx context.Context, db users.DB, universeID string, seq int) ([]histTrader, error) {
	metas, err := historyMetas(ctx, db, universeID)
	if err != nil {
		return nil, err
	}
	var last *histMeta
	for i := range metas {
		if metas[i].seq <= seq {
			last = &metas[i]
		}
	}
	if last == nil {
		return nil, nil
	}
	var tj []byte
	if err := db.QueryRow(ctx, `SELECT traders FROM census_history WHERE id = $1`, last.id).Scan(&tj); err != nil {
		return nil, err
	}
	var prev []histTrader
	if err := json.Unmarshal(tj, &prev); err != nil {
		return nil, err
	}
	scored := len(prev) > 0
	for _, p := range prev {
		scored = scored && p.Score != nil
	}
	if scored || len(prev) == 0 {
		return prev, nil
	}
	tl, err := historyRows(ctx, db, universeID)
	if err != nil {
		return nil, err
	}
	var upTo []statRow
	for _, r := range tl {
		if r.seq <= seq {
			upTo = append(upTo, r)
		}
	}
	kills := killsAlong(upTo)
	for i := range prev {
		prev[i].Kills = kills[strings.ToLower(prev[i].Name)]
	}
	return prev, nil
}

// killsAlong are the kills each trader (by lower-case name) made along
// rows, in order.
func killsAlong(rows []statRow) map[string]int64 {
	out := map[string]int64{}
	blown := map[int]int{}
	for _, row := range rows {
		byRecord := map[int]string{}
		for _, t := range row.traders {
			byRecord[t.Index] = strings.ToLower(t.Name)
		}
		for _, t := range row.traders {
			if was, ok := blown[t.Index]; ok {
				if k, n := credit(was, t); n > 0 {
					if name, ok := byRecord[k]; ok {
						out[name] += int64(n)
					}
				}
			}
			blown[t.Index] = t.BlownUp
		}
	}
	return out
}

// histMeta is a census history row without its numbers.
type histMeta struct {
	id        int64
	seq, date int
	at        time.Time
}

// historyMetas are the game's census history rows on its current
// timeline, in order, without their numbers.
func historyMetas(ctx context.Context, db users.DB, universeID string) ([]histMeta, error) {
	sr, err := loadSaveRows(ctx, db, universeID)
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, `SELECT id, seq, game_date, taken_at FROM census_history
		WHERE universe_id = $1 ORDER BY seq, taken_at, id`, universeID)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (histMeta, error) {
		var m histMeta
		err := r.Scan(&m.id, &m.seq, &m.date, &m.at)
		return m, err
	})
	if err != nil {
		return nil, err
	}
	var seqs []int
	for _, m := range all {
		seqs = append(seqs, m.seq)
	}
	on := map[int]bool{}
	for _, s := range timeline(sr.current, sr.known(seqs...), sr.from) {
		on[s] = true
	}
	var out []histMeta
	for _, m := range all {
		if on[m.seq] {
			out = append(out, m)
		}
	}
	return out, nil
}
