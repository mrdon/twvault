package game

import (
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/dos"
)

// TestTW2002Versions installs each TradeWars 2002 version from the
// embedded archives, creates the universe, runs maintenance and checks the
// game reaches its title screen over the serial link.
func TestTW2002Versions(t *testing.T) {
	if testing.Short() {
		t.Skip("creates a universe per version (a few minutes in parallel)")
	}
	// 1.03d is left out: most of this package plays it.
	vs := pre3Versions()
	for _, id := range []string{"3.01", "3.02", "3.04", "3.05", "3.08", "3.09"} {
		vs = append(vs, versions[id])
	}
	for _, v := range vs {
		t.Run(v.ID, func(t *testing.T) {
			t.Parallel()
			dirs := Dirs{Data: t.TempDir()}
			if err := dirs.Install(v, func(string) {}); err != nil {
				t.Fatalf("install: %v", err)
			}
			s := &Session{Version: v, GameDir: dirs.GameDir(v), Caller: Caller{Name: "Test Player", Node: 1}}
			if err := s.Prepare(func(msg string) { t.Log(msg) }); err != nil {
				t.Fatalf("prepare: %v", err)
			}
			checkTitle(t, s)
		})
	}
}

// checkTitle starts the game and waits for its first [Pause] prompt on the
// serial link, then hangs up.
func checkTitle(t *testing.T, s *Session) {
	t.Helper()
	out := &syncBuf{}
	s.Out, s.In = out, dos.NewInput()
	done := make(chan error, 1)
	go func() { done <- s.Run() }()
	deadline := time.Now().Add(120 * time.Second)
	for !strings.Contains(out.String(), "[Pause]") {
		select {
		case err := <-done:
			t.Fatalf("game exited before its title screen: %v\n%q", err, out.String())
		case <-time.After(200 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			s.In.Close()
			t.Fatalf("no [Pause] prompt; output:\n%q", out.String())
		}
	}
	s.In.Close() // drop carrier
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		// Known: 2ba (and 2ba-p1) keep running after carrier drops here.
		t.Log("game did not exit after carrier drop")
	}
}
