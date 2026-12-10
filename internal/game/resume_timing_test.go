package game

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/replay"
)

// How long resuming takes for a session that sat idle at a prompt, the
// bulk of a long call: TWVAULT_RESUME_TIMING=30s idles that long, then
// times the catch-up. Off by default (it takes the idle time).
func TestResumeTiming(t *testing.T) {
	idle, err := time.ParseDuration(os.Getenv("TWVAULT_RESUME_TIMING"))
	if err != nil {
		t.Skip("set TWVAULT_RESUME_TIMING to an idle time, e.g. 30s")
	}
	v, _ := Lookup("1.03d")
	dirs := Dirs{Data: t.TempDir()}
	if err := dirs.Install(v, func(string) {}); err != nil {
		t.Fatal(err)
	}
	a := &Session{Version: v, GameDir: dirs.GameDir(v), Caller: Caller{Name: "Tester", Node: 1}}
	if err := a.Prepare(func(string) {}); err != nil {
		t.Fatal(err)
	}
	rec := filepath.Join(t.TempDir(), "a.twrec")
	out := &syncBuf{}
	var m *dos.Machine
	a.Out, a.In, a.Record = out, dos.NewInput(), rec
	a.Started = func(mm *dos.Machine) { mm.MaxBusy = 0.5; m = mm }
	done := make(chan error, 1)
	go func() { done <- a.Run() }()
	playPlan(t, out, a.In, done, []string{"move", "d", "stop"})
	c0 := m.CPU.Cycles // racy read, for a rough rate only
	time.Sleep(idle)
	t.Logf("idle at a prompt: %.0f instructions/s", float64(m.CPU.Cycles-c0)/idle.Seconds())
	m.Suspend()
	if err := <-done; !errors.Is(err, dos.ErrStopped) {
		t.Fatalf("suspended game: %v", err)
	}
	fi, _ := os.Stat(rec)

	r, err := replay.Open(rec)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	b := &Session{Version: v, GameDir: t.TempDir(), In: dos.NewInput(), Out: &syncBuf{},
		Record: filepath.Join(t.TempDir(), "b.twrec")}
	b.Resume = &Resume{From: r, Live: func(m *dos.Machine, took time.Duration) {
		t.Logf("caught up %d instructions (%v of play, recording %d bytes) in %v",
			m.CPU.Cycles, sessionLength(t, rec), fi.Size(), took)
		m.Stop()
	}}
	if err := b.Run(); !errors.Is(err, dos.ErrStopped) {
		t.Fatalf("resumed game: %v", err)
	}
}
