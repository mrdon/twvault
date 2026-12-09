package users_test

import (
	"context"
	"errors"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// Each layout keeps its own skin; picking a layout leaves the others'.
func TestHelperPrefsKeepEachLayoutsSkin(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	u, err := users.Create(ctx, pool, "prefs-"+testdb.Unique()+"@example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}
	p, err := users.GetHelperPrefs(ctx, pool, u.ID)
	if err != nil || p.Layout != "" || len(p.Skins) != 0 {
		t.Fatalf("before any choice: %+v, %v", p, err)
	}
	for _, step := range [][2]string{{"hud", "lcars"}, {"classic", "bbs"}, {"off", ""}} {
		if err := users.SetHelperPrefs(ctx, pool, u.ID, step[0], step[1]); err != nil {
			t.Fatal(err)
		}
	}
	p, err = users.GetHelperPrefs(ctx, pool, u.ID)
	if err != nil || p.Layout != "off" || p.Skins["hud"] != "lcars" || p.Skins["classic"] != "bbs" || len(p.Skins) != 2 {
		t.Fatalf("after: %+v, %v", p, err)
	}
	if err := users.SetHelperPrefs(ctx, pool, u.ID, "hud", "win95"); err != nil {
		t.Fatal(err)
	}
	if p, _ = users.GetHelperPrefs(ctx, pool, u.ID); p.Layout != "hud" || p.Skins["hud"] != "win95" || p.Skins["classic"] != "bbs" {
		t.Fatalf("changed hud's skin: %+v", p)
	}
}

func TestHelperPrefsRefuseUnknownNames(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	u, err := users.Create(ctx, pool, "prefs-"+testdb.Unique()+"@example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][2]string{{"", ""}, {"panel", "win95"}, {"hud", "windows"}, {"HUD", "lcars"}} {
		if err := users.SetHelperPrefs(ctx, pool, u.ID, bad[0], bad[1]); !errors.Is(err, users.ErrHelperPref) {
			t.Errorf("SetHelperPrefs(%q, %q) = %v", bad[0], bad[1], err)
		}
	}
	if p, _ := users.GetHelperPrefs(ctx, pool, u.ID); p.Layout != "" {
		t.Fatalf("stored %+v", p)
	}
}
