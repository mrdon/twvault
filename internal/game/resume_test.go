package game

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/replay"
	"github.com/mrdon/twvault/internal/screen"
)

// A 1.03d session suspended part way (as a restarting server does) is
// rebuilt from its recording alone and carries on live: at the switch the
// rebuilt game's files and screen are exactly what the suspended one
// left, and the resumed recording replays from the start, through the
// switch, to the same files and event stream as the resumed session.
func TestSuspendResume103d(t *testing.T) {
	if testing.Short() {
		t.Skip("creates a universe and plays a session")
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

	// The first server: play a while, then suspend at the main prompt.
	rec1 := filepath.Join(t.TempDir(), "a.twrec")
	outA, scrA := &syncBuf{}, screen.New(screen.Width, screen.Height)
	var mA *dos.Machine
	a.Out, a.In, a.Record = io.MultiWriter(outA, scrA), dos.NewInput(), rec1
	a.Started = func(m *dos.Machine) { mA = m }
	done := make(chan error, 1)
	go func() { done <- a.Run() }()
	playPlan(t, outA, a.In, done, []string{"move", "d", "i", "c", "stop"})
	mA.Suspend()
	if err := <-done; !errors.Is(err, dos.ErrStopped) {
		t.Fatalf("suspended game: %v", err)
	}
	hashA, _ := replay.TreeHash(a.GameDir)

	// The next server: rebuild the session from the recording, then play
	// on live.
	r1, err := replay.Open(rec1)
	if err != nil {
		t.Fatal(err)
	}
	defer r1.Close()
	rec2 := filepath.Join(t.TempDir(), "b.twrec")
	outB, scrB := &syncBuf{}, screen.New(screen.Width, screen.Height)
	var evsB bytes.Buffer
	var hashLive string
	var linesLive []string
	var cyclesLive uint64
	var took time.Duration
	b := &Session{Version: v, GameDir: t.TempDir(), In: dos.NewInput(), Out: outB, Record: rec2}
	b.Events = events.New(&evsB, events.Options{})
	b.Resume = &Resume{From: r1, CatchUp: scrB, Live: func(m *dos.Machine, d time.Duration) {
		hashLive, _ = replay.TreeHash(b.GameDir)
		linesLive, cyclesLive, took = scrB.Lines(), m.CPU.Cycles, d
		// The player's one repaint, as text for playPlan to read.
		io.WriteString(outB, strings.Join(linesLive, "\r\n"))
	}}
	done = make(chan error, 1)
	go func() { done <- b.Run() }()
	playPlan(t, outB, b.In, done, []string{"d", "move", "trade", "move", "trade", "quit"})
	b.Events.Close()
	if err := <-done; err != nil {
		t.Fatalf("resumed game: %v", err)
	}
	t.Logf("caught up %d instructions (%v of play) in %v", cyclesLive, sessionLength(t, rec1), took)
	if hashLive != hashA {
		t.Errorf("game files at the switch differ from the suspended game's")
	}
	if !slices.Equal(linesLive, scrA.Lines()) {
		t.Errorf("screen at the switch:\n%s\nsuspended:\n%s", strings.Join(linesLive, "\n"), strings.Join(scrA.Lines(), "\n"))
	}
	// The repaint draws the same screen.
	re := screen.New(screen.Width, screen.Height)
	re.Write(scrA.Dump())
	if !slices.Equal(re.Lines(), scrA.Lines()) {
		t.Errorf("the dumped screen redraws differently")
	}

	// The resumed recording is one session, from the first server's start
	// to the resumed game's exit.
	r2, err := replay.Open(rec2)
	if err != nil {
		t.Fatal(err)
	}
	defer r2.Close()
	var evsC bytes.Buffer
	c := &Session{GameDir: t.TempDir()}
	c.Events = events.New(&evsC, events.Options{})
	if err := Replay(c, r2, ReplayOptions{}); err != nil {
		t.Fatalf("replaying the resumed recording: %v", err)
	}
	c.Events.Close()
	hashB, _ := replay.TreeHash(b.GameDir)
	if hashC, _ := replay.TreeHash(c.GameDir); hashB != hashC {
		t.Errorf("replayed game files differ from the resumed game's")
	}
	eb, ec := comparable(t, evsB.Bytes()), comparable(t, evsC.Bytes())
	for i := range max(len(eb), len(ec)) {
		if i >= len(eb) || i >= len(ec) || eb[i] != ec[i] {
			t.Fatalf("event %d differs:\nresumed  %.400s\nreplayed %.400s", i, at(eb, i), at(ec, i))
		}
	}
}

// sessionLength is the game time a recording covers, from its start to
// its last tick.
func sessionLength(t *testing.T, path string) time.Duration {
	r, err := replay.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var last int64
	for {
		e, err := r.Next()
		if err != nil {
			break
		}
		if e.Kind == dos.JTick {
			last = e.Time
		}
	}
	return time.Unix(0, last).Sub(r.Header().Start)
}
