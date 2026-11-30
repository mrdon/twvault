package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/dos"
)

// TestYankeeTrader installs each Yankee Trader release from its embedded
// archive, runs first-time setup and maintenance, then starts the door
// over the emulated serial port until it shows its first prompt and hangs
// up (no keystrokes are sent to the game).
func TestYankeeTrader(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the full universe generator in the emulator")
	}
	for _, id := range []string{"yt-3.6", "yt-3.2", "yt-3.1", "yt-3.0", "yt-2.8b", "yt-2.0", "yt-1.0"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			v, err := Lookup(id)
			if err != nil {
				t.Fatal(err)
			}
			dirs := Dirs{Data: t.TempDir()}
			if err := dirs.Install(v, func(string) {}); err != nil {
				t.Fatal(err)
			}
			out := &syncBuf{}
			s := &Session{Version: v, GameDir: dirs.GameDir(v), Caller: Caller{Name: "Test Player"}, Out: out, In: dos.NewInput()}
			if err := s.Prepare(func(string) {}); err != nil {
				t.Fatalf("prepare: %v", err)
			}
			for _, f := range []string{"YTDATA.DAT", lastMaintFile} {
				if _, err := os.Stat(filepath.Join(s.GameDir, f)); err != nil {
					t.Errorf("after prepare: %v", err)
				}
			}

			done := make(chan error, 1)
			go func() { done <- s.Run() }()
			deadline := time.After(60 * time.Second)
			for !strings.Contains(out.String(), "alias you wish to use") {
				select {
				case err := <-done:
					t.Fatalf("game exited before its first prompt: %v\n%s", err, out.String())
				case <-deadline:
					t.Fatalf("no first prompt; output:\n%s", out.String())
				case <-time.After(100 * time.Millisecond):
				}
			}
			s.In.Close() // carrier drop
			select {
			case err := <-done:
				if err != nil {
					t.Errorf("run after hang-up: %v", err)
				}
			case <-time.After(30 * time.Second):
				t.Error("game did not exit after carrier drop")
			}
		})
	}
}
