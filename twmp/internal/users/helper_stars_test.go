package users_test

import (
	"context"
	"slices"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// Stars are nil until chosen (the helper's defaults), then the list as
// saved, an empty one included; they don't disturb the layout and skins.
func TestHelperStars(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	u, err := users.Create(ctx, pool, "stars-"+testdb.Unique()+"@example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}
	st := users.HelperStars{DB: pool, UserID: u.ID}
	if ids, err := st.Load(ctx); err != nil || ids != nil {
		t.Fatalf("before any choice: %v, %v", ids, err)
	}
	// Stars before a layout: the row is made with no layout chosen.
	if err := st.Save(ctx, []string{"goto", "pair:3:2"}); err != nil {
		t.Fatal(err)
	}
	if p, err := users.GetHelperPrefs(ctx, pool, u.ID); err != nil || p.Layout != "" {
		t.Fatalf("prefs after stars: %+v, %v", p, err)
	}
	if err := users.SetHelperPrefs(ctx, pool, u.ID, "hud", "lcars"); err != nil {
		t.Fatal(err)
	}
	if ids, err := st.Load(ctx); err != nil || !slices.Equal(ids, []string{"goto", "pair:3:2"}) {
		t.Fatalf("after a layout change: %v, %v", ids, err)
	}
	if err := st.Save(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if ids, err := st.Load(ctx); err != nil || ids == nil || len(ids) != 0 {
		t.Fatalf("all unstarred: %v, %v", ids, err)
	}
	if p, err := users.GetHelperPrefs(ctx, pool, u.ID); err != nil || p.Layout != "hud" || p.Skins["hud"] != "lcars" {
		t.Fatalf("stars changed the prefs: %+v, %v", p, err)
	}
}
