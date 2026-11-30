package game

import (
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/dos"
)

// TestVersionsReachFirstScreen installs each release below (the early
// TradeWars and Star Trader), runs its setup and maintenance, then starts
// the game until its first screen shows and hangs up (no keystrokes are
// sent to the game).
func TestVersionsReachFirstScreen(t *testing.T) {
	if testing.Short() {
		t.Skip("runs universe generators in the emulator")
	}
	for id, want := range firstScreens {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			v, err := Lookup(id)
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
			runToText(t, s, want)
		})
	}
}

// firstScreens is text each version shows before it first
// waits for the player (TW2 10.x either pauses its title or asks about an
// alias straight away, depending on timing).
var firstScreens = map[string]string{
	"tw2001-1.2":  "[Pause]",
	"tw2-6.10":    "to continue",
	"tw2-10.0":    "to continue|alias",
	"tw2-11.20":   "alias",
	"tw2-10.20":   "to continue|alias",
	"tw2-11.14":   "alias",
	"tw2-pascal":  "(-*-)",
	"st1000-0.9b": "Press ENTER to Continue",
}

func containsAny(s string, subs []string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// runToText runs the game until want ("|"-separated alternatives) appears in its output, then hangs
// up and waits for it to exit.
func runToText(t *testing.T, s *Session, want string) {
	t.Helper()
	out := &syncBuf{}
	s.Out, s.In = out, dos.NewInput()
	runToTextIO(t, s, out, want)
}

// runToTextIO is runToText with the session's output already attached.
func runToTextIO(t *testing.T, s *Session, out *syncBuf, want string) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- s.Run() }()
	deadline := time.After(60 * time.Second)
	for !containsAny(out.String(), strings.Split(want, "|")) {
		select {
		case err := <-done:
			t.Fatalf("game exited before %q: %v\n%s", want, err, out.String())
		case <-deadline:
			s.In.Close()
			t.Fatalf("no %q; output:\n%s", want, out.String())
		case <-time.After(100 * time.Millisecond):
		}
	}
	s.In.Close() // hang up
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("run after hang-up: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Error("game did not exit after hang-up")
	}
}
