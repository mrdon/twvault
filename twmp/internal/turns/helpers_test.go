package turns

import (
	"context"
	"io"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/play"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// The web app's Play page talks to turns through play.Sessions.
var _ play.Sessions = (*Service)(nil).Play()

// newPlayer makes a user with a unique handle.
func newPlayer(t *testing.T, pool *pgxpool.Pool) (id, handle string) {
	t.Helper()
	ctx := context.Background()
	u, err := users.Create(ctx, pool, "turn-"+testdb.Unique()+"@example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}
	handle, err = users.SetHandle(ctx, pool, u.ID, "T"+testdb.Unique())
	if err != nil {
		t.Fatal(err)
	}
	return u.ID, handle
}

// newUniverse records a ready universe whose state is the blob key,
// with owner and players as members.
func newUniverse(t *testing.T, pool *pgxpool.Pool, key, owner string, players ...string) string {
	t.Helper()
	ctx := context.Background()
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO universes (name, owner_id, created_by, status, initial_blob)
		VALUES ('Turns test', $1, $1, 'ready', $2) RETURNING id::text`, owner, key).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO universe_members (universe_id, user_id, role) VALUES ($1, $2, 'owner')`,
		id, owner); err != nil {
		t.Fatal(err)
	}
	for _, p := range players {
		if _, err := pool.Exec(ctx, `INSERT INTO universe_members (universe_id, user_id) VALUES ($1, $2)`,
			id, p); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

// screen collects a turn's output as the player's terminal would.
type screen struct {
	mu   sync.Mutex
	text strings.Builder
	eof  chan struct{}
	seen int
}

func watchScreen(r io.Reader) *screen {
	s := &screen{eof: make(chan struct{})}
	go func() {
		defer close(s.eof)
		buf := make([]byte, 4096)
		for {
			n, err := r.Read(buf)
			s.mu.Lock()
			s.text.Write(buf[:n])
			s.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return s
}

var ansiRE = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

// plain is everything shown so far, without colours.
func (s *screen) plain() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return ansiRE.ReplaceAllString(s.text.String(), "")
}

// next waits for the screen to go quiet with new output and returns the
// screen's last line and the output new since the last call; "" if the
// output ended.
func (s *screen) next(t *testing.T, within time.Duration) (last, fresh string) {
	t.Helper()
	deadline := time.Now().Add(within)
	prev, still := "", 0
	for time.Now().Before(deadline) {
		select {
		case <-s.eof:
			return "", ""
		case <-time.After(100 * time.Millisecond):
		}
		cur := s.plain()
		if cur != prev {
			prev, still = cur, 0
			continue
		}
		if still++; still >= 4 && len(cur) > s.seen {
			fresh = cur[s.seen:]
			s.seen = len(cur)
			lines := strings.Split(strings.TrimRight(cur, " \r\n"), "\n")
			return strings.TrimSpace(lines[len(lines)-1]), fresh
		}
	}
	t.Fatalf("no new output in %v:\n%s", within, tail(s.plain()))
	return "", ""
}

// playedWithin bounds each wait on a played call, well inside go test's
// own timeout, so a stall fails its test with the screen and every
// goroutine's stack instead of timing the whole package out.
const playedWithin = 4 * time.Minute

// waitTurn waits for turn to end and returns Wait's error; scr, if
// given, is shown if it stalls.
func waitTurn(t *testing.T, turn *Turn, scr *screen) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- turn.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(playedWithin):
		stalled(t, "the call didn't end", scr)
		return nil
	}
}

// waitEOF waits for the turn's output to end.
func (s *screen) waitEOF(t *testing.T, within time.Duration) {
	t.Helper()
	select {
	case <-s.eof:
	case <-time.After(within):
		stalled(t, "Read never returned io.EOF", s)
	}
}

// stalled fails t with what it was waiting for, the screen so far and
// every goroutine's stack.
func stalled(t *testing.T, what string, scr *screen) {
	t.Helper()
	shown := "(not watched)"
	if scr != nil {
		shown = tail(scr.plain())
	}
	buf := make([]byte, 1<<20)
	buf = buf[:runtime.Stack(buf, true)]
	t.Fatalf("%s in time; screen:\n%s\ngoroutines:\n%s", what, shown, buf)
}

func tail(s string) string {
	if len(s) > 1500 {
		return s[len(s)-1500:]
	}
	return s
}
