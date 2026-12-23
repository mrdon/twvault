package turns

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/tw103d/census"
	"github.com/mrdon/twvault/twmp/internal/blob"
	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/snapshot"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// banged is one real Big Bang shared by the tests that play: it is
// about 20 s of emulated CPU.
var banged struct {
	once  sync.Once
	dir   string
	store blob.FS
	data  []byte
	err   error
}

// realService returns a service over a store holding a real banged
// universe's initial state, and that state's blob key.
func realService(t *testing.T) (*Service, string) {
	t.Helper()
	if testing.Short() {
		t.Skip("runs TradeWars on the emulator")
	}
	pool := testdb.Open(t)
	ctx := context.Background()
	banged.once.Do(func() {
		if banged.dir, banged.err = os.MkdirTemp("", "twmp-turns"); banged.err != nil {
			return
		}
		banged.store = blob.FS{Dir: filepath.Join(banged.dir, "blobs")}
		bases := &snapshot.Bases{Dir: filepath.Join(banged.dir, "bases"), Blobs: banged.store}
		work, _ := os.MkdirTemp(banged.dir, "bang")
		banged.data, banged.err = universes.Bang(ctx, bases, work, universes.Edits{}, func(string) {})
	})
	if banged.err != nil {
		t.Fatal(banged.err)
	}
	key := "universes/test-" + testdb.Unique() + "/initial.zip"
	if err := banged.store.Put(ctx, key, bytes.NewReader(banged.data)); err != nil {
		t.Fatal(err)
	}
	svc := &Service{Pool: pool, Blobs: banged.store,
		Bases:   &snapshot.Bases{Dir: filepath.Join(banged.dir, "bases"), Blobs: banged.store},
		WorkDir: filepath.Join(t.TempDir(), "work")}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		svc.Shutdown(ctx)
	})
	return svc, key
}

// restored unpacks the blob at key and returns the game directory.
func restored(t *testing.T, svc *Service, key string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "game")
	if err := svc.restore(context.Background(), key, dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

// gameNow is the time on the calendar of the game saved at key: new
// games are set in universes.CalendarYear, not the host's year.
func gameNow(t *testing.T, svc *Service, key string) time.Time {
	t.Helper()
	return game.GameNow(restored(t, svc, key))
}

func twdata(t *testing.T, dir string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "TWDATA.DAT"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// playToCommand answers the game's prompts (making a new trader if the
// game asks) until its main command prompt.
func playToCommand(t *testing.T, scr *screen, turn *Turn) string {
	t.Helper()
	var all strings.Builder
	for range 200 {
		last, fresh := scr.next(t, 3*time.Minute)
		all.WriteString(fresh)
		var keys string
		switch {
		case last == "":
			t.Fatalf("the game ended early:\n%s", tail(scr.plain()))
		case strings.HasPrefix(last, "Command ["):
			return all.String()
		case strings.Contains(last, "[Pause]"):
			keys = "\r"
		case strings.Contains(last, "(B)BS Name"):
			keys = "n"
		case strings.Contains(last, "What Alias"):
			keys = "Zed\r"
		case strings.Contains(last, "name your ship"):
			keys = "Probe\r"
		case strings.Contains(last, "is what you want"), strings.Contains(last, "Confirmed?"):
			keys = "y"
		default:
			continue // more to come: a slow (e.g. -race) machine pauses mid-screen
		}
		if _, err := turn.Write([]byte(keys)); err != nil {
			t.Fatal(err)
		}
	}
	t.Fatal("never reached the command prompt")
	return ""
}

// endTurn hangs up and waits for the save; the screen reaches EOF.
func endTurn(t *testing.T, scr *screen, turn *Turn) {
	t.Helper()
	start := time.Now()
	turn.Hangup()
	if err := waitTurn(t, turn, scr); err != nil {
		t.Fatal(err)
	}
	scr.waitEOF(t, 10*time.Second)
	t.Logf("hang-up to saved: %v", time.Since(start))
	if _, err := turn.Write([]byte("x")); !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("Write after the end: %v", err)
	}
}

// A whole turn: a new player makes a trader, hangs up mid-game, and the
// game is saved as a new snapshot; the next turn finds the trader.
func TestPlayTurn(t *testing.T) {
	svc, key := realService(t)
	ctx := context.Background()
	owner, handle := newPlayer(t, svc.Pool)
	other, _ := newPlayer(t, svc.Pool)
	id := newUniverse(t, svc.Pool, key, owner, other)
	ref := &referee{}
	svc.Referee = ref
	if bytes.Contains(twdata(t, restored(t, svc, key)), []byte(handle)) {
		t.Fatal("the new universe already has the player")
	}

	start := time.Now()
	turn, err := svc.OpenTurn(ctx, id, owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("open: %v", time.Since(start))
	if _, err := svc.Open(ctx, id, other); !errors.Is(err, ErrBusy) {
		t.Fatalf("another player opened a busy universe: %v", err)
	}
	if u, err := universes.Get(ctx, svc.Pool, id, other); err != nil || u.OnNow != handle || u.LastPlayer != "" {
		t.Errorf("during the turn: on now %q, last played by %q (%v)", u.OnNow, u.LastPlayer, err)
	}
	scr := watchScreen(turn)
	playToCommand(t, scr, turn)
	t.Logf("open to command prompt: %v", time.Since(start))
	var live int
	select { // the new trader's turns, from the game's status events
	case live = <-turn.TurnsLeft():
	case <-time.After(30 * time.Second):
		t.Error("no turns left during the call")
	}
	endTurn(t, scr, turn)
	var stored *int
	if err := svc.Pool.QueryRow(ctx, `SELECT turns_left FROM universe_members WHERE universe_id = $1 AND user_id = $2`,
		id, owner).Scan(&stored); err != nil || stored == nil || *stored != live || live <= 0 {
		t.Errorf("turns left stored %v (live %d): %v", stored, live, err)
	}
	if turn.Nights() != 0 {
		t.Errorf("ran %d nights on a universe banged today", turn.Nights())
	}
	// The saved turn was judged on a census of its files, which hold the
	// new trader under the player's handle.
	if ends := ref.got(); len(ends) != 1 || ends[0].UserID != owner || ends[0].UniverseID != id ||
		ends[0].Census == nil {
		t.Errorf("judged %+v", ends)
	} else if p, ok := ends[0].Census.Player(handle); !ok || p.Credits <= 0 {
		t.Errorf("census has no %s: %+v", handle, ends[0].Census.Players)
	}

	saved := turn.SavedKey()
	if saved != SnapshotKey(id, 1) {
		t.Fatalf("saved as %q", saved)
	}
	if u, err := universes.Get(ctx, svc.Pool, id, other); err != nil || u.OnNow != "" || u.LastPlayer != handle || u.LastPlayedAt == nil {
		t.Errorf("after the turn: on now %q, last played by %q (%v)", u.OnNow, u.LastPlayer, err)
	}
	dir := restored(t, svc, saved)
	if !bytes.Contains(twdata(t, dir), []byte(handle)) {
		t.Fatal("the saved game has no trader for the player")
	}
	if m, _ := filepath.Glob(filepath.Join(svc.WorkDir, id, "turn-*")); len(m) != 0 {
		t.Errorf("working directory left behind: %q", m)
	}
	if _, err := os.Stat(filepath.Join(svc.WorkDir, id)); !os.IsNotExist(err) {
		t.Errorf("the universe's empty turn folder was left behind: %v", err)
	}

	// The turn is free again, and the next one starts from the save:
	// no new-player questions this time.
	turn2, err := svc.OpenTurn(ctx, id, owner)
	if err != nil {
		t.Fatal(err)
	}
	scr2 := watchScreen(turn2)
	shown := playToCommand(t, scr2, turn2)
	if strings.Contains(shown, "What Alias") {
		t.Error("the second turn asked for a new trader")
	}
	// The player's info screen shows their turns left, which the call's
	// last words repeat (ending.go).
	if _, err := turn2.Write([]byte("i")); err != nil {
		t.Fatal(err)
	}
	playToCommand(t, scr2, turn2)
	endTurn(t, scr2, turn2)
	if e := turn2.Ending(); !e.HasTurns || e.TurnsLeft <= 0 || e.Destroyed {
		t.Errorf("ending = %+v, want the turns left", e)
	}
	if turn2.SavedKey() != SnapshotKey(id, 2) {
		t.Errorf("second save as %q", turn2.SavedKey())
	}
	var active time.Time
	if err := svc.Pool.QueryRow(ctx, `SELECT last_active_at FROM universes WHERE id = $1`, id).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if time.Since(active) > time.Minute {
		t.Errorf("last_active_at %v not updated", active)
	}
}

// A universe last maintained three days ago runs three nights on
// waking, each on its own date, before the game.
func TestCatchUpOnOpen(t *testing.T) {
	svc, key := realService(t)
	ctx := context.Background()
	owner, _ := newPlayer(t, svc.Pool)

	// The initial state, as if the universe had been left three days.
	dir := restored(t, svc, key)
	ago := game.GameNow(dir).AddDate(0, 0, -3).Format("2006-01-02")
	if err := os.WriteFile(filepath.Join(dir, ".tw-maintenance"), []byte(ago+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	base, err := svc.Bases.Ensure(ctx, universes.Version)
	if err != nil {
		t.Fatal(err)
	}
	data, err := snapshot.Pack(dir, base)
	if err != nil {
		t.Fatal(err)
	}
	old := "universes/test-" + testdb.Unique() + "/old.zip"
	if err := svc.Blobs.Put(ctx, old, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	id := newUniverse(t, svc.Pool, old, owner)
	ref := &referee{}
	svc.Referee = ref

	start := time.Now()
	turn, err := svc.OpenTurn(ctx, id, owner)
	if err != nil {
		t.Fatal(err)
	}
	scr := watchScreen(turn)
	playToCommand(t, scr, turn)
	t.Logf("open with 3 nights to command prompt: %v", time.Since(start))
	if n := strings.Count(scr.plain(), "Maintenance for "); n != 3 || turn.Nights() != 3 {
		t.Errorf("%d nights shown, %d run; want 3", n, turn.Nights())
	}
	endTurn(t, scr, turn)
	got, err := os.ReadFile(filepath.Join(restored(t, svc, turn.SavedKey()), ".tw-maintenance"))
	if err != nil {
		t.Fatal(err)
	}
	if today := gameNow(t, svc, key).Format("2006-01-02"); strings.TrimSpace(string(got)) != today {
		t.Errorf("saved game last maintained %q, want %s", got, today)
	}
	// A census after the nights, then one at the turn's end.
	if ends := ref.got(); len(ends) != 2 || ends[0].Census == nil || ends[1].Census == nil ||
		ends[1].At.Before(ends[0].At) {
		t.Errorf("judged %+v", ends)
	}
}

// A server shutdown set not to suspend calls (or with a call it can't
// suspend) hangs up live turns and waits for their saves.
func TestShutdown(t *testing.T) {
	svc, key := realService(t)
	svc.ResumeWindow = -1
	ctx := context.Background()
	owner, _ := newPlayer(t, svc.Pool)
	id := newUniverse(t, svc.Pool, key, owner)
	turn, err := svc.OpenTurn(ctx, id, owner)
	if err != nil {
		t.Fatal(err)
	}
	scr := watchScreen(turn)
	scr.next(t, 3*time.Minute) // the game is up
	sctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if err := svc.Shutdown(sctx); err != nil {
		t.Fatal(err)
	}
	if err := waitTurn(t, turn, scr); err != nil {
		t.Fatal(err)
	}
	if turn.SavedKey() == "" {
		t.Error("shutdown didn't save the turn")
	}
	scr.waitEOF(t, 10*time.Second)
	if _, err := svc.Open(ctx, id, owner); !errors.Is(err, ErrShuttingDown) {
		t.Errorf("Open after shutdown: %v", err)
	}
	if l, err := take(ctx, svc.Pool, id, owner, time.Minute, 0); err != nil {
		t.Errorf("refused Open kept the turn: %v", err)
	} else {
		l.release(ctx, svc.Pool)
	}
}

// referee keeps a census of each look it is asked to judge.
type referee struct {
	mu   sync.Mutex
	ends []Count
}

// Count is a census the referee was shown, as the real one (package
// victory) takes it.
type Count struct {
	UniverseID, UserID string
	Census             *census.Census
	At                 time.Time
}

func (r *referee) Look(dir, universeID, userID string, at time.Time) Judgement {
	c, _ := census.Read(dir)
	return func(context.Context) error {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.ends = append(r.ends, Count{UniverseID: universeID, UserID: userID, Census: c, At: at})
		return nil
	}
}

func (r *referee) SettleGame(context.Context, string, time.Time) error { return nil }

func (r *referee) got() []Count {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Count(nil), r.ends...)
}
