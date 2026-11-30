package game

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/dos"
)

func TestUltimateUniverseInstallAndPrepare(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the setup programs in the emulator")
	}
	v, err := Lookup("uu-2.04")
	if err != nil {
		t.Fatal(err)
	}
	dirs := Dirs{Data: t.TempDir()}
	if err := dirs.Install(v, func(string) {}); err != nil {
		t.Fatalf("install: %v", err)
	}
	s := &Session{Version: v, GameDir: dirs.GameDir(v), Caller: Caller{Name: "Test Player", Node: 1}}
	if err := s.Prepare(func(string) {}); err != nil {
		t.Fatalf("prepare: %v", err)
	}
	for _, f := range []string{"ULTIMATE.EXE", "GALAXY.UU", "CONFIG.U@", "BBS.U1", lastMaintFile} {
		if _, err := os.Stat(filepath.Join(s.GameDir, f)); err != nil {
			t.Errorf("after prepare: %v", err)
		}
	}
}

// TestUltimateUniverseFirstPrompt starts the game until its title screen
// waits for a key ("PAUSED"; "Allow The SysOp to Watch you Play?" follows
// the keypress). UU ignores a hang-up at that screen (it waits for its own
// inactivity timeout), so the test stops the machine instead.
func TestUltimateUniverseFirstPrompt(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the setup programs in the emulator")
	}
	v, err := Lookup("uu-2.04")
	if err != nil {
		t.Fatal(err)
	}
	dirs := Dirs{Data: t.TempDir()}
	if err := dirs.Install(v, func(string) {}); err != nil {
		t.Fatalf("install: %v", err)
	}
	s := &Session{Version: v, GameDir: dirs.GameDir(v), Caller: Caller{Name: "Test Player", Node: 1}}
	if err := s.Prepare(func(string) {}); err != nil {
		t.Fatalf("prepare: %v", err)
	}
	var m *dos.Machine
	started := make(chan struct{})
	s.Started = func(mm *dos.Machine) { m = mm; close(started) }
	out := &syncBuf{}
	s.Out, s.In = out, dos.NewInput()
	done := make(chan error, 1)
	go func() { done <- s.Run() }()
	deadline := time.After(60 * time.Second)
	for !strings.Contains(out.String(), "PAUSED") {
		select {
		case err := <-done:
			t.Fatalf("game exited before its first prompt: %v\n%s", err, out.String())
		case <-deadline:
			t.Fatalf("no first prompt; output:\n%s", out.String())
		case <-time.After(100 * time.Millisecond):
		}
	}
	<-started
	m.Stop()
	if err := <-done; !errors.Is(err, dos.ErrStopped) {
		t.Errorf("run after stop: %v", err)
	}
}
