package game

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/dos"
)

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestGalwar(t *testing.T) {
	for _, id := range []string{"galwar-7.5", "galwar-7.6"} {
		t.Run(id, func(t *testing.T) { testGalwar(t, id) })
	}
}

func testGalwar(t *testing.T, id string) {
	v, err := Lookup(id)
	if err != nil {
		t.Fatal(err)
	}
	dirs := Dirs{Data: t.TempDir()}
	if err := dirs.Install(v, func(string) {}); err != nil {
		t.Fatalf("install: %v", err)
	}
	dir := dirs.GameDir(v)
	ctl, err := os.ReadFile(filepath.Join(dir, "GALWAR.CTL"))
	if err != nil || !strings.Contains(string(ctl), "INTERNAL") {
		t.Fatalf("GALWAR.CTL not configured: %v %q", err, ctl)
	}

	// With no players, maintenance is skipped (7.5 would crash).
	s := &Session{Version: v, GameDir: dir, Caller: Caller{Name: "Test Player", Node: 1}}
	if err := s.Prepare(func(string) {}); err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "MAINT.TXT")); err == nil {
		t.Fatal("maintenance ran with no players")
	}

	// The door builds the universe on first run and reaches its prompt.
	runToPrompt(t, s)
	if _, err := os.Stat(filepath.Join(dir, "SECTORS.GW")); err != nil {
		t.Fatalf("universe not created: %v", err)
	}

	// Identical players would crash maintenance, so it is still skipped.
	seedGalwarPlayers(t, dir, galwar7Users, 5000, 5000, 5000)
	if galwarMaintSafe(dir) {
		t.Fatal("maintenance allowed with identical players")
	}
	// Three distinct players: maintenance runs and completes.
	seedGalwarPlayers(t, dir, galwar7Users, 1000, 20000, 300000)
	if !galwarMaintSafe(dir) {
		t.Fatal("maintenance not allowed with three players")
	}
	if err := s.Prepare(func(string) {}); err != nil {
		t.Fatalf("prepare with players: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "MAINT.TXT")); err != nil {
		t.Fatalf("maintenance did not run: %v", err)
	}
}

// seedGalwarPlayers writes minimal active user records 1-3 (a test
// fixture standing in for players who have signed up).
func seedGalwarPlayers(t *testing.T, dir string, u galwarUsers, credits ...int32) {
	t.Helper()
	p := filepath.Join(dir, u.file)
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	pstr := func(r []byte, s string) { r[0] = byte(len(s)); copy(r[1:], s) }
	for i, cr := range credits {
		r := make([]byte, u.rec)
		r[0] = 1                                     // active
		binary.LittleEndian.PutUint16(r[1:], 100)    // turns left
		pstr(r[4:35], "PLAYER "+string(rune('A'+i))) // real name
		pstr(r[35:66], "PLAYER "+string(rune('A'+i)))
		pstr(r[66:75], "11-28-26")                        // last day
		binary.LittleEndian.PutUint16(r[75:], 20)         // holds
		binary.LittleEndian.PutUint32(r[83:], 30)         // fighters
		binary.LittleEndian.PutUint32(r[87:], uint32(cr)) // credits
		binary.LittleEndian.PutUint16(r[221:], 1)         // sector
		copy(data[(i+1)*u.rec:], r)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// runToPrompt runs the door until its first prompt, then leaves it.
func runToPrompt(t *testing.T, s *Session) {
	t.Helper()
	out := &syncBuf{}
	s.Out, s.In = out, dos.NewInput()
	done := make(chan error, 1)
	go func() { done <- s.Run() }()
	const prompt = "xit ? " // "[E]xit ?", split by colour escapes
	deadline := time.Now().Add(30 * time.Second)
	for !strings.Contains(out.String(), prompt) {
		select {
		case err := <-done:
			t.Fatalf("game exited before its prompt: %v\n%s", err, out.String())
		case <-time.After(50 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatalf("no prompt; output:\n%s", out.String())
		}
	}
	s.In.Write([]byte("E\r"))
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run: %v", err)
		}
	case <-time.After(30 * time.Second):
		s.In.Close()
		t.Fatal("game did not exit")
	}
}
