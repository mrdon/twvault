package victory

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/internal/tw103d/census"
	"github.com/mrdon/twvault/twmp/internal/blob"
	"github.com/mrdon/twvault/twmp/internal/saves"
	"github.com/mrdon/twvault/twmp/internal/snapshot"
)

// Readying a game's stats, once, the first time they are viewed after
// it ends (no sweep: a game nobody looks at costs nothing). Games that
// were running before the referee kept its censuses (stats_history.go)
// have no history for their early days, so it is read from the game's
// saves, which are all kept: every save on the timeline is read, and
// the last of each game date with no census row is counted as that
// day's (backfilled). Then the warp map is read from the latest save
// and laid out (stats_layout.go). Both are kept, game_stats_maps marking
// the game done, so this runs once a game.

// maxBackfill bounds the saves read: the newest this many on the
// timeline. A 60-day game saved after every call is well under it.
const maxBackfill = 3000

// MapStats is the territory view's map: each sector's place and every
// warp, as pairs of sectors, once each.
type MapStats struct {
	W     int      `json:"w"`
	H     int      `json:"h"`
	XY    [][2]int `json:"xy"`    // sector s at xy[s-1]
	Warps [][2]int `json:"warps"` // [from, to]
}

// ReadyStats backfills game universeID's history and makes its map,
// unless that was done before. blobs nil does neither, marking it done.
func ReadyStats(ctx context.Context, pool *pgxpool.Pool, blobs blob.Store, universeID string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// The row is the lock too: a second viewer waits here for the first
	// and then finds it done.
	tag, err := tx.Exec(ctx, `INSERT INTO game_stats_maps (universe_id) VALUES ($1) ON CONFLICT DO NOTHING`, universeID)
	if err != nil || tag.RowsAffected() == 0 || blobs == nil {
		if err == nil {
			err = tx.Commit(ctx)
		}
		return err
	}
	sr, err := loadSaveRows(ctx, tx, universeID)
	if err != nil {
		return err
	}
	keys, err := blobs.List(ctx, "universes/"+universeID+"/snap-")
	if err != nil {
		return err
	}
	var listed []int
	for _, k := range keys {
		if s := saves.Seq(k); s > 0 {
			listed = append(listed, s)
			if _, ok := sr.keys[s]; !ok {
				sr.keys[s] = k
			}
		}
	}
	var rules *Rules
	if err := tx.QueryRow(ctx, `SELECT victory FROM universes WHERE id = $1`, universeID).Scan(&rules); err != nil {
		return err
	}
	have, err := historyDates(ctx, tx, universeID)
	if err != nil {
		return err
	}
	tl := timeline(sr.current, sr.known(listed...), sr.from)
	if len(tl) > maxBackfill {
		tl = tl[len(tl)-maxBackfill:]
	}
	onTimeline := map[int]bool{}
	for _, s := range tl {
		onTimeline[s] = true
	}
	known := map[int]bool{} // game dates the history has on the timeline
	for _, h := range have {
		if onTimeline[h.seq] {
			known[h.date] = true
		}
	}
	type day struct {
		seq  int
		c    *census.Census
		recs []census.Record
	}
	last := map[int]day{} // by game date
	var dates []int
	for _, s := range tl {
		// The Big Bang's save is before anyone played: no day yet.
		if s == 0 || have.has(s) {
			continue
		}
		data, bank, err := readSave(ctx, blobs, sr.keys[s])
		if err != nil {
			log.Error("twmp: stats backfill", "universe", universeID, "seq", s, "err", err)
			continue
		}
		c, err := census.Parse(data, bank)
		if err != nil {
			continue
		}
		recs, _ := census.Records(data)
		if _, ok := last[c.Day]; !ok {
			dates = append(dates, c.Day)
		}
		last[c.Day] = day{s, c, recs}
	}
	for _, d := range dates {
		if known[d] {
			continue
		}
		x := last[d]
		if _, err := recordHistory(ctx, tx, universeID, x.seq, x.c, x.recs, rules, true); err != nil {
			return err
		}
	}
	if m, err := mapOf(ctx, blobs, sr.keys[sr.current]); err != nil {
		log.Error("twmp: stats map", "universe", universeID, "err", err)
	} else if _, err := tx.Exec(ctx, `UPDATE game_stats_maps SET map = $2 WHERE universe_id = $1`, universeID, m); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// histRow is a history row's save and game date.
type histRow struct{ seq, date int }

type histRows []histRow

func (h histRows) has(seq int) bool {
	for _, r := range h {
		if r.seq == seq {
			return true
		}
	}
	return false
}

func historyDates(ctx context.Context, tx pgx.Tx, universeID string) (histRows, error) {
	rows, err := tx.Query(ctx, `SELECT DISTINCT seq, game_date FROM census_history WHERE universe_id = $1`, universeID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (histRow, error) {
		var h histRow
		err := r.Scan(&h.seq, &h.date)
		return h, err
	})
}

// readSave reads a save's data file and bank (nil if it has none).
func readSave(ctx context.Context, blobs blob.Store, key string) (data, bank []byte, err error) {
	if key == "" {
		return nil, nil, fs.ErrNotExist
	}
	r, err := blobs.Get(ctx, key)
	if err != nil {
		return nil, nil, err
	}
	zip, err := io.ReadAll(r)
	r.Close()
	if err != nil {
		return nil, nil, err
	}
	data, err = snapshot.ReadFile(zip, census.DataFile)
	if err != nil {
		return nil, nil, err
	}
	bank, err = snapshot.ReadFile(zip, census.BankFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	return data, bank, nil
}

// mapOf is the map of the game saved at key.
func mapOf(ctx context.Context, blobs blob.Store, key string) ([]byte, error) {
	data, _, err := readSave(ctx, blobs, key)
	if err != nil {
		return nil, err
	}
	warps, err := census.Warps(data)
	if err != nil {
		return nil, err
	}
	m := MapStats{W: mapW, H: mapH, XY: layout(warps), Warps: [][2]int{}}
	for s := 1; s < len(warps); s++ {
		for _, t := range warps[s] {
			if t > s || !slices.Contains(warps[t], s) {
				m.Warps = append(m.Warps, [2]int{s, t})
			}
		}
	}
	return json.Marshal(m)
}
