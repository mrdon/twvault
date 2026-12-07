// Package activity reads who played when, for /admin/activity: calls
// from universe_turn_log (one row per call, written at its end by
// turns.lease.finish), sign-ups from users, and the live turn leases
// in universe_turns. It only reads; nothing here runs on a timer.
package activity

import (
	"context"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Days is how far back the charts and tops look.
const Days = 30

// Day is one day's calls.
type Day struct {
	Date    time.Time
	Calls   int
	Players int // distinct
}

// Player is a player's calls and time played over Days.
type Player struct {
	ID, Name string
	Calls    int
	Played   time.Duration // over the calls whose start is known
}

// Game is a game's last call and its calls this week.
type Game struct {
	ID, Name       string
	LastAt         time.Time
	LastID, LastBy string // who played last
	Week           int
}

// Share is how many calls went through one helper.
type Share struct {
	Helper string // none, kelvin, twhelp; "" for calls before it was logged
	Calls  int
}

// Week is the sign-ups in the week starting Start.
type Week struct {
	Start time.Time
	Users int
}

// Call is one logged call.
type Call struct {
	PlayerID, Player string
	GameID, Game     string
	Start            *time.Time
	End              time.Time
	TurnsUsed        *int
	Helper           string
}

// Turns is the turns the call used, "" when not known.
func (c Call) Turns() string {
	if c.TurnsUsed == nil {
		return ""
	}
	return strconv.Itoa(*c.TurnsUsed)
}

// Length is the call's length, 0 when its start isn't known.
func (c Call) Length() time.Duration {
	if c.Start == nil {
		return 0
	}
	return c.End.Sub(*c.Start)
}

// Live is a turn being played now.
type Live struct {
	PlayerID, Player string
	GameID, Game     string
	Since            time.Time
}

// Report is everything /admin/activity shows.
type Report struct {
	Days       []Day // oldest first, every day, Days of them
	ByCalls    []Player
	ByTime     []Player
	Games      []Game
	Calls      int           // over Days
	AvgLength  time.Duration // over Days, calls whose start is known
	Timed      int           // how many calls AvgLength is over
	Helpers    []Share
	Signups    []Week // oldest first, 12 weeks
	Recent     []Call
	NowPlaying []Live
}

// Read gathers the report.
func Read(ctx context.Context, db *pgxpool.Pool) (*Report, error) {
	r := &Report{}
	steps := []func(context.Context, *pgxpool.Pool, *Report) error{
		readDays, readPlayers, readGames, readTotals, readHelpers, readSignups, readRecent, readLive,
	}
	for _, f := range steps {
		if err := f(ctx, db, r); err != nil {
			return nil, err
		}
	}
	return r, nil
}

const name = `coalesce(u.handle, nullif(u.display_name, ''), '(no handle)')`

func readDays(ctx context.Context, db *pgxpool.Pool, r *Report) error {
	rows, err := db.Query(ctx, `SELECT d::date::timestamptz, count(l.user_id), count(DISTINCT l.user_id)
		FROM generate_series(current_date - ($1::int - 1), current_date, interval '1 day') d
		LEFT JOIN universe_turn_log l ON l.ended_at >= d AND l.ended_at < d + interval '1 day'
		GROUP BY d ORDER BY d`, Days)
	if err != nil {
		return err
	}
	r.Days, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Day, error) {
		var d Day
		return d, row.Scan(&d.Date, &d.Calls, &d.Players)
	})
	return err
}

func readPlayers(ctx context.Context, db *pgxpool.Pool, r *Report) error {
	q := func(order string) ([]Player, error) {
		rows, err := db.Query(ctx, `SELECT u.id::text, `+name+`, count(*),
				coalesce(sum(l.ended_at - l.started_at) FILTER (WHERE l.started_at IS NOT NULL), '0')
			FROM universe_turn_log l JOIN users u ON u.id = l.user_id
			WHERE l.ended_at > now() - make_interval(days => $1)
			GROUP BY u.id ORDER BY `+order+` LIMIT 10`, Days)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Player, error) {
			var p Player
			return p, row.Scan(&p.ID, &p.Name, &p.Calls, &p.Played)
		})
	}
	var err error
	if r.ByCalls, err = q("3 DESC, 2"); err != nil {
		return err
	}
	if r.ByTime, err = q("4 DESC, 2"); err != nil {
		return err
	}
	// Only those with time to show: old rows have no start.
	kept := r.ByTime[:0]
	for _, p := range r.ByTime {
		if p.Played > 0 {
			kept = append(kept, p)
		}
	}
	r.ByTime = kept
	return nil
}

func readGames(ctx context.Context, db *pgxpool.Pool, r *Report) error {
	rows, err := db.Query(ctx, `SELECT g.id::text, g.name, last.ended_at, last.user_id::text, `+name+`,
			(SELECT count(*) FROM universe_turn_log w WHERE w.universe_id = g.id AND w.ended_at > now() - interval '7 days')
		FROM universes g
		JOIN LATERAL (SELECT l.ended_at, l.user_id FROM universe_turn_log l WHERE l.universe_id = g.id
			ORDER BY l.ended_at DESC LIMIT 1) last ON true
		JOIN users u ON u.id = last.user_id
		ORDER BY last.ended_at DESC LIMIT 25`)
	if err != nil {
		return err
	}
	r.Games, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Game, error) {
		var g Game
		return g, row.Scan(&g.ID, &g.Name, &g.LastAt, &g.LastID, &g.LastBy, &g.Week)
	})
	return err
}

func readTotals(ctx context.Context, db *pgxpool.Pool, r *Report) error {
	return db.QueryRow(ctx, `SELECT count(*), count(started_at),
			coalesce(avg(ended_at - started_at) FILTER (WHERE started_at IS NOT NULL), '0')
		FROM universe_turn_log WHERE ended_at > now() - make_interval(days => $1)`, Days).
		Scan(&r.Calls, &r.Timed, &r.AvgLength)
}

func readHelpers(ctx context.Context, db *pgxpool.Pool, r *Report) error {
	rows, err := db.Query(ctx, `SELECT coalesce(helper, ''), count(*) FROM universe_turn_log
		WHERE ended_at > now() - make_interval(days => $1) GROUP BY 1 ORDER BY 2 DESC, 1`, Days)
	if err != nil {
		return err
	}
	r.Helpers, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Share, error) {
		var s Share
		return s, row.Scan(&s.Helper, &s.Calls)
	})
	return err
}

func readSignups(ctx context.Context, db *pgxpool.Pool, r *Report) error {
	rows, err := db.Query(ctx, `SELECT w::timestamptz, count(u.id)
		FROM generate_series(date_trunc('week', now()) - interval '11 weeks', date_trunc('week', now()), interval '1 week') w
		LEFT JOIN users u ON u.created_at >= w AND u.created_at < w + interval '1 week'
		GROUP BY w ORDER BY w`)
	if err != nil {
		return err
	}
	r.Signups, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Week, error) {
		var w Week
		return w, row.Scan(&w.Start, &w.Users)
	})
	return err
}

func readRecent(ctx context.Context, db *pgxpool.Pool, r *Report) error {
	rows, err := db.Query(ctx, `SELECT u.id::text, `+name+`, g.id::text, g.name, l.started_at, l.ended_at,
			l.turns_used, coalesce(l.helper, '')
		FROM universe_turn_log l JOIN users u ON u.id = l.user_id JOIN universes g ON g.id = l.universe_id
		ORDER BY l.ended_at DESC LIMIT 50`)
	if err != nil {
		return err
	}
	r.Recent, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Call, error) {
		var c Call
		return c, row.Scan(&c.PlayerID, &c.Player, &c.GameID, &c.Game, &c.Start, &c.End, &c.TurnsUsed, &c.Helper)
	})
	return err
}

func readLive(ctx context.Context, db *pgxpool.Pool, r *Report) error {
	rows, err := db.Query(ctx, `SELECT u.id::text, `+name+`, g.id::text, g.name, t.taken_at
		FROM universe_turns t JOIN users u ON u.id = t.user_id JOIN universes g ON g.id = t.universe_id
		WHERE t.expires_at > now() ORDER BY t.taken_at`)
	if err != nil {
		return err
	}
	r.NowPlaying, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Live, error) {
		var l Live
		return l, row.Scan(&l.PlayerID, &l.Player, &l.GameID, &l.Game, &l.Since)
	})
	return err
}
