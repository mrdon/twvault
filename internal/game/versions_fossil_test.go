package game

import (
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/dos"
)

// TestFossilDoorsReachFirstPrompt installs each FOSSIL door, runs it until
// its first prompt over the player connection, then hangs up and expects
// the door to notice the lost carrier and exit.
func TestFossilDoorsReachFirstPrompt(t *testing.T) {
	cases := []struct{ id, prompt string }{
		{"galwar-6.1", "alias?"},
		{"galemp-6.2", "PRESS SPACE BAR"},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			v, err := Lookup(tc.id)
			if err != nil {
				t.Fatal(err)
			}
			if v.IO != IOFossil {
				t.Fatalf("IO = %v, want IOFossil", v.IO)
			}
			dirs := Dirs{Data: t.TempDir()}
			if err := dirs.Install(v, func(string) {}); err != nil {
				t.Fatalf("install: %v", err)
			}
			s := &Session{Version: v, GameDir: dirs.GameDir(v), Caller: Caller{Name: "Test Player", Node: 1}}
			if err := s.Prepare(func(string) {}); err != nil {
				t.Fatalf("prepare: %v", err)
			}
			out := &syncBuf{}
			s.Out, s.In = out, dos.NewInput()
			done := make(chan error, 1)
			go func() { done <- s.Run() }()
			deadline := time.Now().Add(60 * time.Second)
			for !strings.Contains(out.String(), tc.prompt) {
				select {
				case err := <-done:
					t.Fatalf("door exited before its prompt: %v\n%s", err, out.String())
				case <-time.After(50 * time.Millisecond):
				}
				if time.Now().After(deadline) {
					t.Fatalf("no prompt; output:\n%s", out.String())
				}
			}
			s.In.Close() // hang up
			select {
			case err := <-done:
				t.Logf("exit after hang-up: %v", err)
			case <-time.After(30 * time.Second):
				t.Fatal("door did not exit after losing carrier")
			}
		})
	}
}
