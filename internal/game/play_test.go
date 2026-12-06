package game

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/events"
)

// spinSession is a session whose game never exits by itself and never
// looks for the carrier (a serial door spinning in a loop).
func spinSession(t *testing.T) *Session {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "SPIN.COM"), []byte{0xEB, 0xFE}, 0o644); err != nil {
		t.Fatal(err)
	}
	v := Version{ID: "spin", Exe: "SPIN.COM", IO: IOSerial}
	return &Session{Version: v, GameDir: dir, Caller: Caller{Name: "Tester"}, In: dos.NewInput(), Out: io.Discard}
}

// waitMachine waits for p's game to start.
func waitMachine(t *testing.T, p *Play) *dos.Machine {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if m := p.Machine(); m != nil {
			return m
		}
	}
	t.Fatal("the game never started")
	return nil
}

// A game that ignores the hang-up is stopped after the grace period, and
// says so; the caller's Started still sees its machine, with MaxBusy set.
func TestPlayHangupGrace(t *testing.T) {
	s := spinSession(t)
	var seen *dos.Machine
	s.Started = func(m *dos.Machine) { seen = m }
	p := Start(context.Background(), s, Limits{MaxBusy: 0.75, Grace: 100 * time.Millisecond})
	m := waitMachine(t, p)
	p.Hangup()
	err := p.Wait()
	if !errors.Is(err, ErrGraceOver) || !errors.Is(err, dos.ErrStopped) {
		t.Fatalf("err = %v, want ErrGraceOver wrapping dos.ErrStopped", err)
	}
	if seen != m || m.MaxBusy != 0.75 {
		t.Errorf("Started saw %p (game %p), MaxBusy %v", seen, m, m.MaxBusy)
	}
	if !s.In.Closed() {
		t.Error("the hang-up didn't drop the carrier")
	}
	if s.Started == nil || s.HelperStarted != nil {
		t.Error("Start didn't put the session's hooks back")
	}
}

// Wall drops the carrier when it runs out, as a hang-up would.
func TestPlayWall(t *testing.T) {
	s := spinSession(t)
	p := Start(context.Background(), s, Limits{Wall: 100 * time.Millisecond, Grace: 100 * time.Millisecond})
	if err := p.Wait(); !errors.Is(err, ErrGraceOver) {
		t.Fatalf("err = %v, want ErrGraceOver", err)
	}
}

// Stop stops the game at once, and the piped event stream ends with it.
func TestPlayStopEndsPipe(t *testing.T) {
	s := spinSession(t)
	stream := s.PipeEvents(events.Options{})
	read := make(chan error, 1)
	go func() {
		_, err := io.ReadAll(stream)
		read <- err
	}()
	p := Start(context.Background(), s, Limits{})
	waitMachine(t, p)
	p.Stop()
	err := p.Wait()
	if !errors.Is(err, dos.ErrStopped) || errors.Is(err, ErrGraceOver) {
		t.Fatalf("err = %v, want dos.ErrStopped alone", err)
	}
	select {
	case err := <-read:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the event stream didn't end with the game")
	}
}

// A Win32 game refuses what only the DOS machine can do, rather than
// quietly running without it (A3: a --record that wrote nothing).
func TestWin32Refuses(t *testing.T) {
	v, err := Lookup("3.34b")
	if err != nil || !v.Win32 {
		t.Skip("no Win32 version 3.34b")
	}
	for name, s := range map[string]*Session{
		"record": {Record: filepath.Join(t.TempDir(), "x.twrec")},
		"events": {Events: events.New(io.Discard, events.Options{})},
		"helper": {Helper: &Helper{ID: "h"}},
	} {
		s.Version, s.GameDir, s.In = v, t.TempDir(), dos.NewInput()
		if err := s.Run(); !errors.Is(err, ErrNotOnWin32) {
			t.Errorf("%s: err = %v, want ErrNotOnWin32", name, err)
		}
	}
	s := &Session{Version: v, GameDir: t.TempDir(), In: dos.NewInput()}
	if err := Run(context.Background(), s, Limits{MaxBusy: 0.5}); err == nil {
		t.Error("MaxBusy on a Win32 game: no error")
	}
}

// The helper's PC runs on the game's calendar, not the host's.
func TestHelperClock(t *testing.T) {
	gameDir, helperDir := t.TempDir(), t.TempDir()
	if err := setDayOffset(gameDir, 3); err != nil {
		t.Fatal(err)
	}
	// INT 20h: the helper quits at once, before calling the game.
	if err := os.WriteFile(filepath.Join(helperDir, "H.COM"), []byte{0xCD, 0x20}, 0o644); err != nil {
		t.Fatal(err)
	}
	var got time.Time
	s := &Session{GameDir: gameDir, HelperDir: helperDir, Helper: &Helper{ID: "h", Exe: "H.COM", COM: 1},
		In: dos.NewInput(), Out: io.Discard, HelperStarted: func(m *dos.Machine) { got = m.Now() }}
	if err := s.runWithHelper(func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	want := time.Now().AddDate(0, 0, 3)
	if d := got.Sub(want); d < -time.Minute || d > time.Minute {
		t.Errorf("helper's clock %v, want the game's %v", got, want)
	}
}

// Locked sees the game lock, held by this process or another.
func TestLocked(t *testing.T) {
	dir := t.TempDir()
	if Locked(dir) {
		t.Fatal("locked before anyone took it")
	}
	s := &Session{Version: Version{ID: "x"}, GameDir: dir, Caller: Caller{Name: "Tester"}}
	release, err := s.Lock()
	if err != nil {
		t.Fatal(err)
	}
	if !Locked(dir) {
		t.Error("not locked while held")
	}
	release()
	if Locked(dir) {
		t.Error("locked after release")
	}
}
