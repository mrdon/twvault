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

// game makes a ready game with the given members (the first owns it).
func game(t *testing.T, pool *pgxpool.Pool, name, visibility string, members ...string) string {
	t.Helper()
	ctx := context.Background()
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO universes (name, owner_id, status, visibility) VALUES ($1, $2, 'ready', $3)
		RETURNING id::text`, name, members[0], visibility).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, u := range members {
		if _, err := pool.Exec(ctx, `INSERT INTO universe_members (universe_id, user_id) VALUES ($1, $2)`, id, u); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

// on puts userID on the game's line, as turns' take does.
func on(t *testing.T, pool *pgxpool.Pool, id, userID string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO universe_turns (universe_id, user_id, token, taken_at, expires_at)
		VALUES ($1, $2, gen_random_uuid(), now() - interval '12 minutes', now() + interval '5 minutes')
		ON CONFLICT (universe_id) DO UPDATE SET user_id = EXCLUDED.user_id, token = EXCLUDED.token,
			taken_at = EXCLUDED.taken_at, expires_at = EXCLUDED.expires_at`, id, userID); err != nil {
		t.Fatal(err)
	}
}

// off hangs the game's caller up and tells the notifier, as turns'
// Freed hook does (Freed itself runs in the background).
func off(t *testing.T, pool *pgxpool.Pool, n *Notifier, id, userID string) {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `DELETE FROM universe_turns WHERE universe_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if err := n.Free(ctx, id, userID); err != nil {
		t.Fatal(err)
	}
	if err := n.Send(ctx, id); err != nil {
		t.Fatal(err)
	}
}

func asked(t *testing.T, pool *pgxpool.Pool, id, userID string) bool {
	t.Helper()
	ok, err := Asked(context.Background(), pool, id, userID)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

// Who's on, asking and cancelling.
func TestAskAndCancel(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	zed, _, zedHandle := newUser(t, pool)
	amy, _, _ := newUser(t, pool)
	id := game(t, pool, "Wait test", "public", zed, amy)

	if o, err := Current(ctx, pool, id); err != nil || o != nil {
		t.Fatalf("on a free game: %v, %v", o, err)
	}
	on(t, pool, id, zed)
	o, err := Current(ctx, pool, id)
	if err != nil || o == nil || o.Handle != zedHandle || time.Since(o.Since) < 11*time.Minute {
		t.Fatalf("on now: %+v, %v", o, err)
	}
	for range 2 { // asking twice is harmless
		if err := Ask(ctx, pool, id, amy); err != nil {
			t.Fatal(err)
		}
	}
	if !asked(t, pool, id, amy) {
		t.Fatal("not asked")
	}
	for range 2 {
		if err := Cancel(ctx, pool, id, amy); err != nil {
			t.Fatal(err)
		}
	}
	if asked(t, pool, id, amy) {
		t.Fatal("still asked after cancelling")
	}
}

// Everyone who asked is emailed when the call ends, once: not the
// player who hung up, nor anyone who left the game since.
func TestEmailWhenFree(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	zed, _, _ := newUser(t, pool)
	amy, amyEmail, _ := newUser(t, pool)
	cat, catEmail, _ := newUser(t, pool)
	bob, _, _ := newUser(t, pool)
	id := game(t, pool, "Wait test", "invite", zed, amy, cat, bob)
	mails := &sent{}
	n := &Notifier{DB: pool, Mail: mails, BaseURL: "https://kelvin.example"}

	on(t, pool, id, zed)
	for _, u := range []string{amy, cat, bob, zed} {
		if err := Ask(ctx, pool, id, u); err != nil {
			t.Fatal(err)
		}
	}
	// Bob leaves the (private) game: his ask goes unanswered.
	if _, err := pool.Exec(ctx, `DELETE FROM universe_members WHERE universe_id = $1 AND user_id = $2`, id, bob); err != nil {
		t.Fatal(err)
	}
	// Still busy: nobody is emailed, nobody's ask goes.
	if err := n.Send(ctx, id); err != nil || len(mails.msgs) != 0 || !asked(t, pool, id, amy) {
		t.Fatalf("emails while busy: %+v, %v", mails.msgs, err)
	}

	off(t, pool, n, id, zed)
	got := map[string]mail.Message{}
	for _, m := range mails.msgs {
		got[m.To] = m
	}
	if len(mails.msgs) != 2 || got[amyEmail].To == "" || got[catEmail].To == "" {
		t.Fatalf("emails: %+v", mails.msgs)
	}
	for _, u := range []string{amy, cat, bob, zed} {
		if asked(t, pool, id, u) {
			t.Errorf("%s still waiting after the email", u)
		}
	}
	m := got[amyEmail]
	if m.Subject != "Wait test is free on TW Kelvin" {
		t.Errorf("subject: %q", m.Subject)
	}
	for _, want := range []string{"Wait test is free on TW Kelvin. Play:", "https://kelvin.example/games/" + id + "/play",
		"you asked TW Kelvin to email you", "https://kelvin.example/games/" + id + "\n"} {
		if !strings.Contains(m.Body, want) {
			t.Errorf("email lacks %q:\n%s", want, m.Body)
		}
	}
	if strings.Contains(strings.ToLower(m.Body+m.Subject), "turn") {
		t.Errorf("email calls a call a turn:\n%s", m.Body)
	}
	// Once: the next call's end emails nobody.
	on(t, pool, id, amy)
	off(t, pool, n, id, amy)
	if len(mails.msgs) != 2 {
		t.Fatalf("emailed again: %+v", mails.msgs)
	}
}

// A waiter who got on themselves and hangs up isn't emailed about
// their own call; the others are.
func TestNoEmailToSelf(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	zed, _, _ := newUser(t, pool)
	amy, _, _ := newUser(t, pool)
	cat, catEmail, _ := newUser(t, pool)
	id := game(t, pool, "Wait test", "public", zed, amy, cat)
	mails := &sent{}
	n := &Notifier{DB: pool, Mail: mails, BaseURL: "https://kelvin.example"}

	on(t, pool, id, zed)
	for _, u := range []string{amy, cat} {
		if err := Ask(ctx, pool, id, u); err != nil {
			t.Fatal(err)
		}
	}
	// Zed's lease expired (his server died: no hang-up, no email) and
	// amy got on before anyone was told.
	on(t, pool, id, amy)
	off(t, pool, n, id, amy)
	if len(mails.msgs) != 1 || mails.msgs[0].To != catEmail {
		t.Fatalf("emails: %+v", mails.msgs)
	}
	if asked(t, pool, id, amy) {
		t.Error("amy still waits for her own game")
	}
}

// A game that's over emails nobody; the asks just go.
func TestNoEmailWhenOver(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	zed, _, _ := newUser(t, pool)
	amy, _, _ := newUser(t, pool)
	id := game(t, pool, "Wait test", "public", zed, amy)
	mails := &sent{}
	n := &Notifier{DB: pool, Mail: mails, BaseURL: "https://kelvin.example"}

	on(t, pool, id, zed)
	if err := Ask(ctx, pool, id, amy); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE universes SET ended_at = now() WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	off(t, pool, n, id, zed)
	if len(mails.msgs) != 0 || asked(t, pool, id, amy) {
		t.Fatalf("emails about an ended game: %+v", mails.msgs)
	}
}
