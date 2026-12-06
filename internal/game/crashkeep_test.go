package game

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/mrdon/twvault/internal/replay"
)

// crashCOM reads the clock (so the journal has something to replay),
// prints a line and exits with code AL.
func crashCOM(code byte) []byte {
	return append([]byte{
		0xB4, 0x2C, 0xCD, 0x21, // mov ah,2Ch; int 21h
		0xB4, 0x09, 0xBA, 0x10, 0x01, 0xCD, 0x21, // mov ah,9; mov dx,110h; int 21h
		0xB8, code, 0x4C, 0xCD, 0x21, // mov ax,4Cxxh; int 21h
	}, "Runtime error 100 at 0000:0000.$"...)
}

// TestKeepCrashes runs a sysop program that fails, and one that doesn't,
// with CrashDirEnv set: only the failure is kept, and its recording
// replays to the same exit.
func TestKeepCrashes(t *testing.T) {
	keep := t.TempDir()
	t.Setenv(CrashDirEnv, keep)
	dir := t.TempDir()
	for name, code := range map[string]byte{"FAIL.COM": 100, "OK.COM": 0} {
		if err := os.WriteFile(filepath.Join(dir, name), crashCOM(code), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := &Session{Version: Version{ID: "test", Exe: "GAME.EXE"}, GameDir: dir}
	if err := s.local(Step{Exe: "OK.COM"}); err != nil {
		t.Fatal(err)
	}
	err := s.local(Step{Exe: "FAIL.COM"})
	var exit *ExitError
	if !errors.As(err, &exit) || exit.Code != 100 {
		t.Fatalf("FAIL.COM: %v, want exit code 100", err)
	}
	ents, _ := os.ReadDir(keep)
	if len(ents) != 1 || !ents[0].IsDir() {
		t.Fatalf("kept %v, want one failed run", ents)
	}
	run := filepath.Join(keep, ents[0].Name())
	for _, f := range []string{"run.twrec", "screen.txt", "after.zip"} {
		if _, err := os.Stat(filepath.Join(run, f)); err != nil {
			t.Error(err)
		}
	}

	r, err := replay.Open(filepath.Join(run, "run.twrec"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	// Replay looks the version up by ID; the header names the test's.
	rs := &Session{GameDir: t.TempDir()}
	err = replayAs(rs, r, s.Version, ReplayOptions{})
	if !errors.As(err, &exit) || exit.Code != 100 {
		t.Fatalf("replay: %v, want exit code 100", err)
	}
}
