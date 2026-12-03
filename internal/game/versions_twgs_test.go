package game

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/dos"
)

func TestAddTWGSRegistered(t *testing.T) {
	if _, err := Lookup("3.34b-reg"); err != nil { // not already added from the environment
		t.Cleanup(func() { delete(versions, "3.34b-reg") })
	}
	AddTWGSRegistered("example.org")
	v, err := Lookup("3.34b-reg")
	if err != nil {
		t.Fatal(err)
	}
	base, _ := Lookup("3.34b")
	if v.Title() != base.Title()+" (registered)" || v.Site != "example.org" || base.Site != "" || !v.Win32 {
		t.Errorf("3.34b-reg: %q site %q (base site %q)", v.Title(), v.Site, base.Site)
	}
	if got := win32CmdLine("TW2002.EXE", false, v.Site, "A B"); !strings.Contains(got, " SITE=example.org ") ||
		!strings.Contains(got, " TWUSER=A%20B ") {
		t.Errorf("registered command line %q", got)
	}
	if got := win32CmdLine("TEDIT.EXE", true, "", ""); !strings.Contains(got, " SITE=Unknown ") || !strings.Contains(got, " SYSOP ") {
		t.Errorf("unregistered sysop command line %q", got)
	}
}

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

// TestTWGS334TEDIT edits a player with TEDIT on the Windows machine and
// reads the change back with a second TEDIT run.
func TestTWGS334TEDIT(t *testing.T) {
	if testing.Short() {
		t.Skip("runs BIGBANG, the game and TEDIT in the Windows emulator")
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
	// A new universe has no players: make one with the game itself
	// (title, menu T, the hidden Enter, no log, a new character, quit).
	keys := []string{" ", "T", "\r", "N", " ", "Y", "pw1234\r", "pw1234\r", "B",
		"Testship\r", "Y", "Testhome\r", "Q", "Q", "Y"}
	if code, err := s.runWin32("TW2002.EXE", win32Job, keys); err != nil || code != 0 {
		t.Fatalf("making a player: code %d, %v", code, err)
	}
	edit := []string{"U", "1\r", "H", "4242\r", "X", "Q"}
	if code, err := s.runWin32("TEDIT.EXE", win32Job, edit); err != nil || code != 0 {
		t.Fatalf("TEDIT edit: code %d, %v", code, err)
	}
	screen := &watchWriter{want: "4,242", seen: make(chan struct{})}
	s.Screen = screen
	if code, err := s.runWin32("TEDIT.EXE", win32Job, []string{"U", "1\r", "X", "Q"}); err != nil || code != 0 {
		t.Fatalf("TEDIT view: code %d, %v", code, err)
	}
	select {
	case <-screen.seen:
	default:
		t.Fatalf("TEDIT did not show the edited credits:\n%s", screen.text())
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

// TestTWGS334NextDay moves a Win32 game on a day: the night's EXTERN runs
// on the game's calendar.
func TestTWGS334NextDay(t *testing.T) {
	if testing.Short() {
		t.Skip("runs BIGBANG and EXTERN twice in the Windows emulator")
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
	if err := s.NextDay(func(string) {}); err != nil {
		t.Fatalf("next day: %v", err)
	}
	if DayOffset(s.GameDir) != 1 || !MaintainedToday(s.GameDir) {
		t.Fatalf("day offset %d, maintained %v", DayOffset(s.GameDir), MaintainedToday(s.GameDir))
	}
}
