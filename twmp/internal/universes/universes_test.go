package universes_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/internal/tw103d/settings"
	"github.com/mrdon/twvault/internal/tw103d/ships"
	"github.com/mrdon/twvault/twmp/internal/blob"
	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/mods"
	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/users"
)

func newUser(t *testing.T, s *universes.Service) string {
	t.Helper()
	u, err := users.Create(context.Background(), s.Pool, "uni-"+testdb.Unique()+"@example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}
	return u.ID
}

// fakeBang stands in for the emulator: it fails for 13 turns a day.
func fakeBang(_ string, e universes.Edits, status func(string)) ([]byte, error) {
	status("Banging...")
	if e.Settings["turns_per_day"] == 13 {
		return nil, errors.New("boom")
	}
	return []byte("universe"), nil
}

func newService(t *testing.T, bang universes.BangFunc) *universes.Service {
	t.Helper()
	return startService(t, testdb.Open(t), bang)
}

func startService(t *testing.T, pool *pgxpool.Pool, bang universes.BangFunc) *universes.Service {
	t.Helper()
	data := t.TempDir()
	s := &universes.Service{Pool: pool, Blobs: blob.FS{Dir: filepath.Join(data, "blobs")},
		WorkDir: filepath.Join(data, "work"), Bang: bang, Mods: mods.Stub}
	ctx, cancel := context.WithCancel(context.Background())
	if err := s.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); s.Wait() })
	return s
}

func waitDone(t *testing.T, s *universes.Service, id string, within time.Duration) *universes.Universe {
	t.Helper()
	deadline := time.Now().Add(within)
	for {
		u, err := universes.Get(context.Background(), s.Pool, id, "")
		if err != nil {
			t.Fatal(err)
		}
		if u.Status == universes.StatusReady || u.Status == universes.StatusFailed {
			return u
		}
		if time.Now().After(deadline) {
			t.Fatalf("still %s: %s", u.Status, u.StatusDetail)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestCreateBangShareJoin(t *testing.T) {
	ctx := context.Background()
	s := newService(t, fakeBang)
	owner, other := newUser(t, s), newUser(t, s)
	spec := universes.Spec{Name: "  Sector 7 ", Visibility: universes.Invite,
		Settings: settings.Values{"turns_per_day": 250}, Mods: []string{"twbank"},
		Ships: universes.Ships{PricePercent: 50, Names: ships.Renames{1: "AT-6 Texan"}}}
	id, err := s.Create(ctx, owner, spec)
	if err != nil {
		t.Fatal(err)
	}
	u := waitDone(t, s, id, 10*time.Second)
	if u.Status != universes.StatusReady || u.InitialBlob != universes.InitialKey(id) || u.Name != "Sector 7" {
		t.Fatalf("universe = %+v", u)
	}
	if u.Settings["turns_per_day"] != 250 || len(u.Mods) != 1 || u.Mods[0] != "twbank" {
		t.Errorf("settings %v mods %v", u.Settings, u.Mods)
	}
	if u.Ships.PricePercent != 50 || u.Ships.Names[1] != "AT-6 Texan" || !u.Ships.Patched() {
		t.Errorf("ships %+v", u.Ships)
	}
	r, err := s.Blobs.Get(ctx, u.InitialBlob)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r)
	r.Close()
	if string(b) != "universe" {
		t.Errorf("blob = %q", b)
	}
	if mine, _ := universes.Mine(ctx, s.Pool, owner); len(mine) != 1 || mine[0].Role != "owner" || !mine[0].OwnedBy(owner) {
		t.Fatalf("owner's games = %+v", mine)
	}

	// Invite-only games aren't listed.
	for _, p := range listPublic(t, s, other) {
		if p.ID == id {
			t.Fatal("invite-only game listed")
		}
	}
	tok, err := universes.NewInvite(ctx, s.Pool, id)
	if err != nil {
		t.Fatal(err)
	}
	if found, err := universes.ByInvite(ctx, s.Pool, tok, other); err != nil || found.ID != id || found.Role != "" {
		t.Fatalf("by invite: %v %v", found, err)
	}
	// A new link turns the old one off.
	tok2, _ := universes.NewInvite(ctx, s.Pool, id)
	if _, err := universes.ByInvite(ctx, s.Pool, tok, other); !errors.Is(err, universes.ErrNotFound) {
		t.Errorf("old invite still works: %v", err)
	}
	if err := universes.Join(ctx, s.Pool, id, other); err != nil {
		t.Fatal(err)
	}
	if err := universes.Join(ctx, s.Pool, id, other); err != nil {
		t.Fatal("joining twice:", err)
	}
	if found, _ := universes.ByInvite(ctx, s.Pool, tok2, other); found.Role != "player" || found.Members != 2 {
		t.Errorf("after join: role %q members %d", found.Role, found.Members)
	}

	if err := universes.SetVisibility(ctx, s.Pool, id, universes.Public); err != nil {
		t.Fatal(err)
	}
	listed := false
	for _, p := range listPublic(t, s, other) {
		listed = listed || p.ID == id
	}
	if !listed {
		t.Error("public game not listed")
	}
}

func listPublic(t *testing.T, s *universes.Service, viewer string) []*universes.Universe {
	t.Helper()
	l, err := universes.PublicList(context.Background(), s.Pool, viewer, 1000)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestFailedBangCanRetry(t *testing.T) {
	ctx := context.Background()
	s := newService(t, fakeBang)
	owner := newUser(t, s)
	id, err := s.Create(ctx, owner, universes.Spec{Name: "Unlucky", Visibility: universes.Public,
		Settings: settings.Values{"turns_per_day": 13}})
	if err != nil {
		t.Fatal(err)
	}
	if u := waitDone(t, s, id, 10*time.Second); u.Status != universes.StatusFailed {
		t.Fatalf("status %s", u.Status)
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE universes SET settings = '{"turns_per_day": 14}' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if err := s.Retry(ctx, id); err != nil {
		t.Fatal(err)
	}
	if u := waitDone(t, s, id, 10*time.Second); u.Status != universes.StatusReady {
		t.Fatalf("after retry: %s", u.Status)
	}
}

func TestSpecChecks(t *testing.T) {
	for _, sp := range []universes.Spec{
		{Name: " ", Visibility: universes.Public},
		{Name: "x", Visibility: "secret"},
		{Name: "x", Visibility: universes.Public, Mods: []string{"nope"}},
		{Name: "x", Visibility: universes.Public, Settings: settings.Values{"turns_per_day": -1}},
		{Name: "x", Visibility: universes.Public, Ships: universes.Ships{PricePercent: 5}},
		{Name: "x", Visibility: universes.Public, Ships: universes.Ships{Names: ships.Renames{3: "~4Red"}}},
		{Name: "x", Visibility: universes.Public, Ships: universes.Ships{Names: ships.Renames{16: "Ghost"}}},
	} {
		if sp.Check(mods.Stub) == nil {
			t.Errorf("%+v accepted", sp)
		}
	}
}

// The real Big Bang: BIGBANG and EXTERN on the emulator, then the
// settings and ship edits, all packed into a zip that unpacks to a game
// directory.
func TestRealBang(t *testing.T) {
	if testing.Short() {
		t.Skip("runs BIGBANG on the emulator")
	}
	want := settings.Values{"turns_per_day": 150, "initial_credits": 5000, "show_stardock": 1, "ferrengi_move": 12}
	edits := universes.Edits{Settings: want,
		Ships: universes.Ships{PricePercent: 50, Names: ships.Renames{0: "*** Parachute ***", 1: "AT-6 Texan"}}}
	var msgs []string
	data, err := universes.Bang(t.TempDir(), edits, func(m string) { msgs = append(msgs, m) })
	if err != nil {
		t.Fatal(err)
	}
	dir := unzip(t, data)
	got, err := settings.Read(dir)
	if err != nil {
		t.Fatal("no TWDATA.DAT in the zip:", err)
	}
	for k, n := range want {
		if got[k] != n {
			t.Errorf("%s = %d, want %d", k, got[k], n)
		}
	}
	stats, err := ships.ReadStats(dir)
	if err != nil {
		t.Fatal("no SHIPSTAT.DAT in the zip:", err)
	}
	if p := stats[1].Price(); p != 13150 {
		t.Errorf("half-price Merchant Cruiser costs %d", p)
	}
	names, err := ships.Names(dir)
	if err != nil {
		t.Fatal(err)
	}
	if names[0] != "*** Parachute ***" || names[1] != "AT-6 Texan" || names[2] != "Scout Marauder" {
		t.Errorf("ship names %q", names)
	}
	if len(msgs) == 0 {
		t.Error("no progress messages")
	}
}

// unzip unpacks a universe zip into a new directory.
func unzip(t *testing.T, data []byte) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		p := filepath.Join(dir, filepath.FromSlash(f.Name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
