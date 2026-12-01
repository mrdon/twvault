package game

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/dos"
)

// TestTWGS334Boots installs TradeWars 2002 v3.34b, creates its universe
// with BIGBANG and runs EXTERN (both on the Windows machine), then starts
// the game as a named player until its title pauses, and hangs up: the
// game must log out and exit by itself.
func TestTWGS334Boots(t *testing.T) {
	if testing.Short() {
		t.Skip("runs BIGBANG, EXTERN and the game in the Windows emulator")
	}
	v, err := Lookup("3.34b")
	if err != nil {
		t.Fatal(err)
	}
	dirs := Dirs{Data: t.TempDir()}
	if err := dirs.Install(v, func(string) {}); err != nil {
		t.Fatalf("install: %v", err)
	}
	s := &Session{Version: v, GameDir: dirs.GameDir(v), Caller: Caller{Name: "Test Player"}}
	if err := s.Prepare(func(string) {}); err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if !s.SetUp() {
		t.Fatal("BIGBANG made no universe")
	}
	out := &watchWriter{want: "[Pause]", seen: make(chan struct{})}
	s.In, s.Out = dos.NewInput(), out
	done := make(chan error, 1)
	go func() { done <- s.Run() }()
	select {
	case <-out.seen:
	case err := <-done:
		t.Fatalf("game ended before its title: %v\n%s", err, out.text())
	case <-time.After(2 * time.Minute):
		t.Fatalf("no title after 2 minutes:\n%s", out.text())
	}
	if !strings.Contains(out.text(), "TradeWars") && !strings.Contains(out.text(), "Trade Wars") {
		t.Errorf("title screen without the game's name:\n%s", out.text())
	}
	s.In.Close() // hang up
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("after hang-up: %v", err)
		}
	case <-time.After(time.Minute):
		t.Fatal("game did not exit after hang-up")
	}
}

// watchWriter collects output and closes seen once want appears.
type watchWriter struct {
	mu   sync.Mutex
	buf  strings.Builder
	want string
	seen chan struct{}
	once sync.Once
}

func (w *watchWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	w.buf.Write(p)
	hit := strings.Contains(w.buf.String(), w.want)
	w.mu.Unlock()
	if hit {
		w.once.Do(func() { close(w.seen) })
	}
	return len(p), nil
}

func (w *watchWriter) text() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}
