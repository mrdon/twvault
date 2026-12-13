package forwards

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/play"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// A fast forward takes from seconds to minutes (each rival plays its
// whole day), so it runs here, not in the request: the player's browser
// may leave or a proxy give up, and it still finishes. Its row in
// forward_jobs is the one per game: claiming it is what lets only one
// run at a time, and the page reads its progress from it, reload or
// not. While it runs it is touched every beat; one left untouched for
// stale was cut off by a restart, and shows as Stopped. The work itself
// is all or nothing (turns.Service.FastForward), so a stopped job left
// the game as it was unless it got as far as Saved.

// Job states.
const (
	Running = "running"
	Done    = "done"
	Failed  = "failed"
	Stopped = "stopped" // running when the server stopped: never stored
)

var (
	beat  = 10 * time.Second
	stale = time.Minute
)

// ErrRunning: the game already has a fast forward under way.
var ErrRunning = errors.New("forwards: a fast forward is already running")

// Job is a game's latest fast forward.
type Job struct {
	UserID    string
	State     string
	Progress  Progress
	StartedAt time.Time
	UpdatedAt time.Time
}

// Over says whether the job has ended, one way or another.
func (j *Job) Over() bool { return j.State != Running }

// Percent is the bar's share done, 0..100.
func (p Progress) Percent() int {
	if p.Max <= 0 {
		return 0
	}
	return p.Value * 100 / p.Max
}

// Shown is the bar's fill in thousandths. It starts at a tenth so the
// bar visibly moves the moment the work starts: the first rival's day
// can take a minute before Value grows, and an empty bar looked stuck.
func (p Progress) Shown() int {
	if p.Max <= 0 {
		return 100
	}
	return 100 + 900*min(p.Value, p.Max)/p.Max
}

// Get is the game's latest fast forward, nil if it never had one.
func Get(ctx context.Context, db users.DB, universeID string) (*Job, error) {
	var j Job
	var userID *string
	var raw []byte
	err := db.QueryRow(ctx, `SELECT user_id::text,
			CASE WHEN state = 'running' AND updated_at < now() - make_interval(secs => $2) THEN 'stopped' ELSE state END,
			progress, started_at, updated_at
		FROM forward_jobs WHERE universe_id = $1`, universeID, stale.Seconds()).
		Scan(&userID, &j.State, &raw, &j.StartedAt, &j.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if userID != nil {
		j.UserID = *userID
	}
	return &j, json.Unmarshal(raw, &j.Progress)
}

// claim makes the game's job userID's, running, unless one runs.
func claim(ctx context.Context, db users.DB, universeID, userID string) error {
	tag, err := db.Exec(ctx, `INSERT INTO forward_jobs (universe_id, user_id, state) VALUES ($1, $2, 'running')
		ON CONFLICT (universe_id) DO UPDATE
			SET user_id = EXCLUDED.user_id, state = 'running', progress = '{}', started_at = now(), updated_at = now()
			WHERE forward_jobs.state <> 'running' OR forward_jobs.updated_at < now() - make_interval(secs => $3)`,
		universeID, userID, stale.Seconds())
	if err == nil && tag.RowsAffected() != 1 {
		err = ErrRunning
	}
	return err
}

func save(ctx context.Context, db users.DB, universeID, state string, p Progress) error {
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `UPDATE forward_jobs SET state = $2, progress = $3, updated_at = now() WHERE universe_id = $1`,
		universeID, state, raw)
	return err
}

// Drop forgets the game's job: one refused before it began, which the
// player was told of at once.
func Drop(ctx context.Context, db users.DB, universeID string) error {
	_, err := db.Exec(ctx, `DELETE FROM forward_jobs WHERE universe_id = $1 AND state <> 'running'`, universeID)
	return err
}

// Runner runs fast forwards in the background.
type Runner struct {
	DB users.DB
	// Message is what the page says of a failure.
	Message func(error) string
	// Result is what the page says once it's done (the game's new date).
	Result func(ctx context.Context, universeID, userID string) string
	wg     sync.WaitGroup
}

// Start claims the game's job for userID and runs f's fast forward in
// the background, on its own context. ErrRunning if one runs already.
// The channel gets nil once the work is under way (its first step), or
// the error that refused it; either way just once.
func (r *Runner) Start(ctx context.Context, f play.Forwarder, universeID, userID string) (<-chan error, error) {
	if err := claim(ctx, r.DB, universeID, userID); err != nil {
		return nil, err
	}
	began := make(chan error, 1)
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		r.run(f, universeID, userID, began)
	}()
	return began, nil
}

// Wait waits, until ctx ends, for jobs under way, as the server stops.
func (r *Runner) Wait(ctx context.Context) error {
	done := make(chan struct{})
	go func() { r.wg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Runner) run(f play.Forwarder, universeID, userID string, began chan<- error) {
	ctx := context.Background()
	var mu sync.Mutex
	t := newTracker()
	started := false
	write := func(state string) {
		if err := save(ctx, r.DB, universeID, state, t.p); err != nil {
			log.Error("twmp: save fast forward progress", "universe", universeID, "err", err)
		}
	}
	stopBeat := make(chan struct{})
	go func() {
		tick := time.NewTicker(beat)
		defer tick.Stop()
		for {
			select {
			case <-stopBeat:
				return
			case <-tick.C:
				mu.Lock()
				write(Running)
				mu.Unlock()
			}
		}
	}()
	err := f.FastForward(ctx, universeID, userID, func(s play.ForwardStep) {
		mu.Lock()
		defer mu.Unlock()
		if !started {
			started = true
			began <- nil
		}
		t.apply(s)
		write(Running)
	})
	close(stopBeat)
	mu.Lock()
	defer mu.Unlock()
	if err != nil {
		log.Error("twmp: fast forward", "universe", universeID, "err", err)
		t.finish("", r.Message(err))
		write(Failed)
	} else {
		t.finish(r.Result(ctx, universeID, userID), "")
		write(Done)
	}
	if !started {
		began <- err
	}
}
