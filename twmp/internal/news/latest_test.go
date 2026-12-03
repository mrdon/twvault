package news

import (
	"context"
	"reflect"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// The viewer sees their own movement too: Nova falls from #1 to #3 in
// her own turn, and both she and Orion see it, as in the rankings real
// 1.03d listed (twtext's 103d_journal_wrap).
func TestLatestIncludesOwnTurn(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	user := func() string {
		u, err := users.Create(ctx, pool, "news-"+testdb.Unique()+"@example.com", "", "")
		if err != nil {
			t.Fatal(err)
		}
		return u.ID
	}
	nova, orion, vex := user(), user(), user()
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO universes (name, owner_id, created_by, status)
		VALUES ('News test', $1, $1, 'ready') RETURNING id::text`, nova).Scan(&id); err != nil {
		t.Fatal(err)
	}
	r := func(names ...string) []events.Ranked {
		var out []events.Ranked
		for i, n := range names {
			out = append(out, events.Ranked{Rank: i + 1, Name: n})
		}
		return out
	}
	for _, s := range []struct {
		who string
		ts  []events.Ranked
	}{
		{orion, r("Orion")},
		{nova, r("Nova", "Orion")},
		{vex, r("Nova", "Orion", "Vex")},
		{nova, r("Orion", "Vex", "Nova")}, // Nova's ship destroyed
	} {
		if err := SaveStandings(ctx, pool, id, s.who, s.ts); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name, who string
		want      []string
	}{
		// Before her last turn: Nova #1, Orion #2, Vex #3.
		{"Nova", nova, []string{"Orion climbed to #1", "Vex climbed to #2", "Nova fell to #3"}},
		// Nothing was listed before his only turn: from just after it.
		{"Orion", orion, []string{"Vex joined at #2", "Nova joined at #3"}},
	} {
		s, err := Latest(ctx, pool, id, c.who)
		if err != nil {
			t.Fatal(err)
		}
		if !s.Since || !reflect.DeepEqual(s.Moves, c.want) {
			t.Errorf("%s sees %q (since %v), want %q", c.name, s.Moves, s.Since, c.want)
		}
	}
	// No turn yet: nothing to compare with.
	if s, err := Latest(ctx, pool, id, user()); err != nil || s.Since {
		t.Errorf("a member who hasn't played: %+v %v", s, err)
	}
}
