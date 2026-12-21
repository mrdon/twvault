package turns

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/replay"
	vt "github.com/mrdon/twvault/internal/screen"
)

// A restart doesn't drop a call: the shutting-down server suspends it
// at the prompt, and the next server, on the same data, rebuilds it
// from its recording when the player calls back, repaints their screen
// and plays on; the call ends and saves as one.
func TestResumeAfterRestart(t *testing.T) {
	t.Parallel()
	c := suspendedCall(t, 0)
	ctx := context.Background()

	svc2 := c.next()
	turn, err := svc2.OpenTurn(ctx, c.id, c.owner)
	if err != nil {
		t.Fatal(err)
	}
	if turn.Nights() != 0 {
		t.Errorf("resuming ran %d nights", turn.Nights())
	}
	scr := watchScreen(turn)
	scr.next(t, time.Minute) // the repaint
	shown := vt.New(vt.Width, vt.Height)
	shown.Write([]byte(scr.raw()))
	if l := shown.CursorLine(); !strings.HasPrefix(strings.TrimSpace(l), "Command [") {
		t.Fatalf("repainted screen's cursor line %q:\n%s", l, strings.Join(shown.Lines(), "\n"))
	}
	// Only the repaint: not the replayed session's output.
	if raw := scr.raw(); !strings.HasPrefix(raw, "\x1b[0m\x1b[2J") || strings.Count(raw, "\x1b[2J") != 1 {
		t.Errorf("the resumed call showed more than its screen:\n%q", tail(raw))
	}
	// Play on: the game answers where it was.
	if _, err := turn.Write([]byte("d")); err != nil {
		t.Fatal(err)
	}
	if shown := playToCommand(t, scr, turn); !strings.Contains(shown, "Sector  :") {
		t.Errorf("no sector display after resuming:\n%s", tail(shown))
	}
	endTurn(t, scr, turn)
	if turn.SavedKey() != SnapshotKey(c.id, 1) {
		t.Fatalf("saved as %q", turn.SavedKey())
	}
	if !bytes.Contains(twdata(t, restored(t, svc2, turn.SavedKey())), []byte(c.handle)) {
		t.Error("the saved game has no trader for the player")
	}
	var calls int
	var stored *int
	if err := svc2.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM universe_turn_log WHERE universe_id = $1),
			(SELECT turns_left FROM universe_members WHERE universe_id = $1 AND user_id = $2)`, c.id, c.owner).
		Scan(&calls, &stored); err != nil || calls != 1 || stored == nil || *stored != c.turns {
		t.Errorf("%d calls logged, turns left %v (want %d): %v", calls, stored, c.turns, err)
	}
	if m, _ := filepath.Glob(filepath.Join(c.work, "*", "*")); len(m) != 0 {
		t.Errorf("left behind: %q", m)
	}
}

// A rebuild that doesn't replay as recorded (the new server's emulator
// runs the game differently) saves the call as it was suspended.
func TestResumeDiverged(t *testing.T) {
	t.Parallel()
	c := suspendedCall(t, 0)
	ctx := context.Background()
	matches, _ := filepath.Glob(filepath.Join(c.work, c.id, "turn-*.twrec"))
	if len(matches) != 1 {
		t.Fatalf("recordings %q", matches)
	}
	moveATick(t, matches[0])

	svc2 := c.next()
	turn, err := svc2.OpenTurn(ctx, c.id, c.owner)
	if err != nil {
		t.Fatal(err)
	}
	scr := watchScreen(turn)
	if err := waitTurn(t, turn, scr); err != nil {
		t.Fatal(err)
	}
	scr.waitEOF(t, 10*time.Second)
	if !strings.Contains(scr.plain(), "couldn't pick up your call") {
		t.Errorf("screen:\n%s", tail(scr.plain()))
	}
	if turn.SavedKey() != SnapshotKey(c.id, 1) ||
		!bytes.Contains(twdata(t, restored(t, svc2, turn.SavedKey())), []byte(c.handle)) {
		t.Errorf("the suspended game wasn't saved (%q)", turn.SavedKey())
	}
	if m, _ := filepath.Glob(filepath.Join(c.work, "*", "*")); len(m) != 0 {
		t.Errorf("left behind: %q", m)
	}
}

// A player who doesn't call back within the window has the call saved
// as it was suspended, by the next server to look.
func TestResumeWindowPasses(t *testing.T) {
	t.Parallel()
	c := suspendedCall(t, time.Second)
	ctx := context.Background()
	svc2 := c.next()
	if err := svc2.CleanWorkDir(ctx); err != nil { // still in the window
		t.Fatal(err)
	}
	if m, _ := filepath.Glob(filepath.Join(c.work, c.id, "turn-*")); len(m) == 0 {
		t.Fatal("a suspended call was cleared inside its window")
	}
	time.Sleep(1500 * time.Millisecond)
	if err := svc2.CleanWorkDir(ctx); err != nil {
		t.Fatal(err)
	}
	var latest *string
	var stored *int
	if err := svc2.Pool.QueryRow(ctx, `SELECT u.latest_blob, m.turns_left FROM universes u
		JOIN universe_members m ON m.universe_id = u.id AND m.user_id = $2 WHERE u.id = $1`, c.id, c.owner).
		Scan(&latest, &stored); err != nil {
		t.Fatal(err)
	}
	if latest == nil || *latest != SnapshotKey(c.id, 1) || stored == nil || *stored != c.turns {
		t.Fatalf("latest %v, turns left %v (want %d)", latest, stored, c.turns)
	}
	if !bytes.Contains(twdata(t, restored(t, svc2, *latest)), []byte(c.handle)) {
		t.Error("the salvaged game has no trader for the player")
	}
	// Too late to resume: the player's next call starts from the save.
	if l, err := resumeLease(ctx, svc2.Pool, c.id, c.owner, time.Minute, 0); err != nil || l != nil {
		t.Errorf("resumable after salvage: %v %v", l, err)
	}
}

// A player can hang up a suspended call instead of picking it up: it is
// saved as left at once, not held for the rest of its window.
func TestHangUpPaused(t *testing.T) {
	t.Parallel()
	c := suspendedCall(t, 0)
	ctx := context.Background()
	svc2 := c.next()
	if ok, err := svc2.HangUpPaused(ctx, c.id, "00000000-0000-0000-0000-000000000000"); err != nil || ok {
		t.Fatalf("someone else hung it up: %v %v", ok, err)
	}
	if ok, err := svc2.HangUpPaused(ctx, c.id, c.owner); err != nil || !ok {
		t.Fatalf("hang up: %v %v", ok, err)
	}
	var latest *string
	var held bool
	if err := svc2.Pool.QueryRow(ctx, `SELECT u.latest_blob,
		EXISTS (SELECT 1 FROM universe_turns t WHERE t.universe_id = u.id) FROM universes u WHERE u.id = $1`, c.id).
		Scan(&latest, &held); err != nil {
		t.Fatal(err)
	}
	if latest == nil || *latest != SnapshotKey(c.id, 1) || held {
		t.Fatalf("latest %v, still held %v", latest, held)
	}
	if ok, err := svc2.HangUpPaused(ctx, c.id, c.owner); err != nil || ok {
		t.Errorf("hung up twice: %v %v", ok, err)
	}
}

// restartCall is a call suspended by a server's shutdown.
type restartCall struct {
	t                 *testing.T
	svc               *Service
	id, owner, handle string
	work              string
	turns             int // the player's turns left when suspended
}

// suspendedCall makes a trader in a new game and suspends the call at
// the command prompt by shutting its server down, with the given
// reconnect window (0: the default).
func suspendedCall(t *testing.T, window time.Duration) *restartCall {
	t.Helper()
	svc, key := realService(t)
	svc.ResumeWindow = window
	ctx := context.Background()
	owner, handle := newPlayer(t, svc.Pool)
	id := newUniverse(t, svc.Pool, key, owner)
	turn, err := svc.OpenTurn(ctx, id, owner)
	if err != nil {
		t.Fatal(err)
	}
	scr := watchScreen(turn)
	playToCommand(t, scr, turn)
	var left int
	select {
	case left = <-turn.TurnsLeft():
	case <-time.After(30 * time.Second):
		t.Fatal("no turns left during the call")
	}
	waitState(t, turn.gs.GameDir, func(c callState) bool { return c.TurnsKnown && c.TurnsLeft == left })
	sctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if err := svc.Shutdown(sctx); err != nil {
		t.Fatal(err)
	}
	if err := waitTurn(t, turn, scr); err != nil || !turn.Suspended() || turn.SavedKey() != "" {
		t.Fatalf("shutdown: %v, suspended %v, saved %q", err, turn.Suspended(), turn.SavedKey())
	}
	scr.waitEOF(t, 10*time.Second)
	var suspended bool
	var server *int32
	if err := svc.Pool.QueryRow(ctx, `SELECT suspended_at IS NOT NULL, server_id FROM universe_turns
		WHERE universe_id = $1`, id).Scan(&suspended, &server); err != nil || !suspended || server != nil {
		t.Fatalf("lease suspended %v, server %v: %v", suspended, server, err)
	}
	return &restartCall{t: t, svc: svc, id: id, owner: owner, handle: handle, work: svc.WorkDir, turns: left}
}

// next is the server after the restart, on the same data.
func (c *restartCall) next() *Service {
	svc := &Service{Pool: c.svc.Pool, Blobs: c.svc.Blobs, Bases: c.svc.Bases, WorkDir: c.work,
		ResumeWindow: c.svc.ResumeWindow}
	c.t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		svc.ResumeWindow = -1 // hang up, as before
		svc.Shutdown(ctx)
	})
	return svc
}

// moveATick rewrites a recording with its last timer tick noted at
// another instruction address than the game was at, so it can't replay:
// a replay checks every tick's CS:IP. (Moving a keystroke a few
// instructions later isn't enough: when the game is polling the
// keyboard in a loop that many instructions long, it takes the key one
// pass later and the replay goes live, waiting for a player.)
func moveATick(t *testing.T, path string) {
	t.Helper()
	r, err := replay.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	var evs []dos.JournalEvent
	for {
		e, err := r.Next()
		if err != nil {
			break
		}
		evs = append(evs, e)
	}
	last := -1
	for i, e := range evs {
		if e.Kind == dos.JTick {
			last = i
		}
	}
	if last < 0 {
		t.Fatal("no timer tick to move")
	}
	evs[last].Val ^= 1 // one byte off in IP
	w, err := replay.CreateFrom(path+".new", r)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range evs {
		w.Put(e)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	r.Close()
	if err := os.Rename(path+".new", path); err != nil {
		t.Fatal(err)
	}
}

// raw is everything shown so far, escapes and all.
func (s *screen) raw() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.text.String()
}
