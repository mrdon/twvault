package game

import (
	"testing"

	"github.com/mrdon/twvault/internal/dos"
)

// A new trader's first move, before any course plot, goes without the
// "marked sector N to be avoided" warning in a new universe (see
// tw1StaleRAM): playPlan fails on the warning. TestRecordReplay103d
// covers 1.03d.
func TestNoAvoidWarningTW1(t *testing.T) {
	for _, id := range []string{"1.01", "1.03"} {
		t.Run(id, func(t *testing.T) { noAvoidWarning(t, id) })
	}
}

func noAvoidWarning(t *testing.T, id string) {
	if testing.Short() {
		t.Skip("creates a universe and plays a session")
	}
	v, _ := Lookup(id)
	dirs := Dirs{Data: t.TempDir()}
	if err := dirs.Install(v, func(string) {}); err != nil {
		t.Fatal(err)
	}
	s := &Session{Version: v, GameDir: dirs.GameDir(v), Caller: Caller{Name: "Tester", Node: 1}}
	if err := s.Prepare(func(string) {}); err != nil {
		t.Fatal(err)
	}
	out := &syncBuf{}
	s.Out, s.In = out, dos.NewInput()
	done := make(chan error, 1)
	go func() { done <- s.Run() }()
	playPlan(t, out, s.In, done, []string{"move", "quit"})
	if err := <-done; err != nil {
		t.Fatalf("game: %v", err)
	}
}
