package scripts_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/scripts"
	"github.com/mrdon/twvault/twmp/internal/users"
)

const src = "meta = {\"name\": \"Hop\", \"when\": \"at_port\", \"description\": \"One warp.\"}\ndef main(a):\n    move(2)\n"

// The cap holds when saves race: many at once never make more than
// MaxPerOwner.
func TestScriptCapUnderRace(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	s := &scripts.Store{Pool: pool}
	u, err := users.Create(ctx, pool, "scripts-"+testdb.Unique()+"@example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}
	for range scripts.MaxPerOwner - 2 {
		if _, err := s.Create(ctx, u.ID, src, scripts.OriginPlayer); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() { s.Create(ctx, u.ID, src, scripts.OriginPlayer) })
	}
	wg.Wait()
	if rows, _ := s.List(ctx, u.ID); len(rows) != scripts.MaxPerOwner {
		t.Fatalf("%d scripts", len(rows))
	}
	if _, err := s.Create(ctx, u.ID, src, scripts.OriginPlayer); !errors.Is(err, scripts.ErrTooMany) {
		t.Fatalf("over the cap: %v", err)
	}
}

func TestScriptsBelongToTheirOwner(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	s := &scripts.Store{Pool: pool}
	var ids []string
	for range 2 {
		u, err := users.Create(ctx, pool, "scripts-"+testdb.Unique()+"@example.com", "", "")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, u.ID)
	}
	me, them := ids[0], ids[1]
	if _, err := s.Create(ctx, me, "def main(a): pass\n", scripts.OriginPlayer); err == nil {
		t.Fatal("saved a script without meta")
	}
	id, err := s.Create(ctx, me, src, scripts.OriginPlayer)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := s.List(ctx, me)
	if err != nil || len(rows) != 1 || rows[0].Name != "Hop" || rows[0].When != assist.WhenPort || rows[0].Description != "One warp." {
		t.Fatalf("%+v %v", rows, err)
	}
	if _, err := s.Get(ctx, them, id); !errors.Is(err, scripts.ErrNotFound) {
		t.Fatalf("someone else's: %v", err)
	}
	if err := s.Update(ctx, them, id, src); !errors.Is(err, scripts.ErrNotFound) {
		t.Fatalf("someone else updated it: %v", err)
	}
	if err := s.Update(ctx, me, id, "meta = {\"name\": \"Hop two\"}\ndef main(a):\n    move(3)\n"); err != nil {
		t.Fatal(err)
	}
	got, err := s.For(me).List(ctx)
	if err != nil || len(got) != 1 || got[0].ID != id {
		t.Fatalf("%+v %v", got, err)
	}
	if r, _ := s.Get(ctx, me, id); r.Name != "Hop two" || r.When != assist.WhenCommand {
		t.Fatalf("after update: %+v", r)
	}
	sc, _ := assist.ParseScript(src)
	if _, err := s.For(me).Save(ctx, sc); err != nil {
		t.Fatal(err)
	}
	if rows, _ := s.List(ctx, me); len(rows) != 2 || rows[0].Origin != scripts.OriginAI {
		t.Fatalf("saved draft: %+v", rows)
	}
	if err := s.Delete(ctx, them, id); !errors.Is(err, scripts.ErrNotFound) {
		t.Fatalf("someone else deleted it: %v", err)
	}
	if err := s.Delete(ctx, me, id); err != nil {
		t.Fatal(err)
	}
	if rows, _ := s.List(ctx, them); len(rows) != 0 {
		t.Fatalf("theirs: %+v", rows)
	}
}
