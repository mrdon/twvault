package waiting

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/mail"
	"github.com/mrdon/twvault/twmp/internal/users"
)

type sent struct {
	mu   sync.Mutex
	msgs []mail.Message
}

func (s *sent) Send(_ context.Context, m mail.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.msgs = append(s.msgs, m)
	return nil
}

func newUser(t *testing.T, pool *pgxpool.Pool) (id, email, handle string) {
	t.Helper()
	ctx := context.Background()
	email = "wait-" + testdb.Unique() + "@example.com"
	u, err := users.Create(ctx, pool, email, "", "")
	if err != nil {
		t.Fatal(err)
	}
	handle, err = users.SetHandle(ctx, pool, u.ID, "W"+testdb.Unique())
	if err != nil {
		t.Fatal(err)
	}
	return u.ID, email, handle
}

// Who's on, and an email once to each player who asked when the call
// ends: not to the caller, nor to anyone who left the game.
func TestWaitForFree(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	zed, _, zedHandle := newUser(t, pool)
	amy, amyEmail, _ := newUser(t, pool)
	bob, _, _ := newUser(t, pool)
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO universes (name, owner_id, status) VALUES ('Wait test', $1, 'ready')
		RETURNING id::text`, zed).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{zed, amy, bob} {
		if _, err := pool.Exec(ctx, `INSERT INTO universe_members (universe_id, user_id) VALUES ($1, $2)`, id, u); err != nil {
			t.Fatal(err)
		}
	}

	if on, err := Current(ctx, pool, id); err != nil || on != nil {
		t.Fatalf("on a free game: %v, %v", on, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO universe_turns (universe_id, user_id, token, taken_at, expires_at)
		VALUES ($1, $2, gen_random_uuid(), now() - interval '12 minutes', now() + interval '5 minutes')`, id, zed); err != nil {
		t.Fatal(err)
	}
	on, err := Current(ctx, pool, id)
	if err != nil || on == nil || on.Handle != zedHandle || time.Since(on.Since) < 11*time.Minute {
		t.Fatalf("on now: %+v, %v", on, err)
	}

	for _, u := range []string{amy, amy, bob, zed} {
		if err := Ask(ctx, pool, id, u); err != nil {
			t.Fatal(err)
		}
	}
	if ok, err := Asked(ctx, pool, id, amy); err != nil || !ok {
		t.Fatalf("Asked = %v, %v", ok, err)
	}
	// Bob leaves the game: he isn't told about it any more.
	if _, err := pool.Exec(ctx, `DELETE FROM universe_members WHERE universe_id = $1 AND user_id = $2`, id, bob); err != nil {
		t.Fatal(err)
	}

	mails := &sent{}
	n := &Notifier{DB: pool, Mail: mails, BaseURL: "https://kelvin.example"}
	if err := n.Free(ctx, id, zed); err != nil {
		t.Fatal(err)
	}
	if len(mails.msgs) != 1 || mails.msgs[0].To != amyEmail {
		t.Fatalf("emails: %+v", mails.msgs)
	}
	m := mails.msgs[0]
	for _, want := range []string{zedHandle + " has hung up", "Wait test is free", "https://kelvin.example/games/" + id + "/play"} {
		if !strings.Contains(m.Body, want) {
			t.Errorf("email lacks %q:\n%s", want, m.Body)
		}
	}
	if strings.Contains(strings.ToLower(m.Body+m.Subject), "turn") {
		t.Errorf("email calls a call a turn:\n%s", m.Body)
	}
	// Once: the next call's end emails nobody.
	if err := n.Free(ctx, id, zed); err != nil || len(mails.msgs) != 1 {
		t.Fatalf("emailed again: %d, %v", len(mails.msgs), err)
	}
	if ok, _ := Asked(ctx, pool, id, amy); ok {
		t.Error("still asked after the email")
	}
}
