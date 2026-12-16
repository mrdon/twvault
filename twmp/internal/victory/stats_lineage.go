package victory

import (
	"context"
	"slices"

	"github.com/mrdon/twvault/twmp/internal/saves"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// The game's timeline, for the end-of-game stats: the saves that led to
// its current state. Loading a save (package saves) makes a copy of it
// the game's latest, with loaded_from naming it; whatever was saved
// between the two was undone. So the timeline runs back from the
// latest save, and at a copy jumps to the save it copies. Every census
// row is keyed by its save, and only those on the timeline count:
// loading a save leaves out what it undid, and loading a later one back
// brings that back.

// timeline is the saves on the timeline among known, oldest first,
// running back from current; from maps a load's copy to the save it
// copies.
func timeline(current int, known []int, from map[int]int) []int {
	ks := slices.Clone(known)
	slices.Sort(ks)
	ks = slices.Compact(ks)
	var out []int
	cur := current
	for i := len(ks) - 1; i >= 0; i-- {
		s := ks[i]
		if s > cur {
			continue
		}
		if f, ok := from[s]; ok && f < s {
			cur = f // a copy: what it copies is on the timeline instead
			continue
		}
		out = append(out, s)
		cur = s
	}
	slices.Reverse(out)
	return out
}

// saveRows is what the timeline needs of a game's recorded saves.
type saveRows struct {
	current int
	keys    map[int]string
	from    map[int]int
}

func loadSaveRows(ctx context.Context, db users.DB, universeID string) (saveRows, error) {
	sr := saveRows{keys: map[int]string{}, from: map[int]int{}}
	var cur string
	if err := db.QueryRow(ctx, `SELECT coalesce(latest_blob, initial_blob, '') FROM universes WHERE id = $1`,
		universeID).Scan(&cur); err != nil {
		return sr, err
	}
	sr.current = saves.Seq(cur)
	if cur != "" {
		sr.keys[sr.current] = cur
	}
	rows, err := db.Query(ctx, `SELECT seq, blob_key, loaded_from FROM universe_snapshots WHERE universe_id = $1`,
		universeID)
	if err != nil {
		return sr, err
	}
	defer rows.Close()
	for rows.Next() {
		var seq int
		var key string
		var from *int
		if err := rows.Scan(&seq, &key, &from); err != nil {
			return sr, err
		}
		sr.keys[seq] = key
		if from != nil {
			sr.from[seq] = *from
		}
	}
	return sr, rows.Err()
}

func (sr saveRows) known(more ...int) []int {
	out := slices.Collect(func(yield func(int) bool) {
		for k := range sr.keys {
			if !yield(k) {
				return
			}
		}
	})
	return append(out, more...)
}
