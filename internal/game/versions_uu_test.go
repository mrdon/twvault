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

// TestStuckStepRetried runs UU's universe build with a cap no run can
// finish under: each run is cut off, and run again Retries more times,
// as a run stuck on an unlucky seed would be.
func TestStuckStepRetried(t *testing.T) {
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
	if err := s.local(v.Setup[0]); err != nil { // unpack
		t.Fatalf("unpack: %v", err)
	}
	runs := 0
	s.Started = func(*dos.Machine) { runs++ }
	st := v.Setup[1]
	st.MaxInstructions = 1_000_000
	if err := s.local(st); !errors.Is(err, dos.ErrTooLong) {
		t.Errorf("a step that never finishes: %v", err)
	}
	if runs != st.Retries+1 {
		t.Errorf("ran %d times, want %d", runs, st.Retries+1)
	}
	// Setup clears what the stuck runs left (runSetup), so the build
	// runs whole next time.
	os.Remove(filepath.Join(s.GameDir, v.SetupCheck))
	if err := s.local(v.Setup[1]); err != nil {
		t.Errorf("after the stuck runs: %v", err)
	}
}
