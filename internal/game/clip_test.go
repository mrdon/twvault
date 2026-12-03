package game

import (
	"bytes"
	"encoding/json"
	"image/gif"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/clip"
	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/replay"
)

// A recorded session replays with its output timed on the game's clock,
// and a stretch of it renders as a small animated GIF. With
// TWVAULT_CLIP_TESTDATA set it also writes the timed output to
// internal/clip/testdata, for clip's own tests.
func TestReplayClip103d(t *testing.T) {
	if testing.Short() {
		t.Skip("creates a universe and plays a session")
	}
	v, _ := Lookup("1.03d")
	dirs := Dirs{Data: t.TempDir()}
	if err := dirs.Install(v, func(string) {}); err != nil {
		t.Fatal(err)
	}
	s := &Session{Version: v, GameDir: dirs.GameDir(v), Caller: Caller{Name: "Tester", Node: 1}}
	if err := s.Prepare(func(string) {}); err != nil {
		t.Fatal(err)
	}
	rec := filepath.Join(t.TempDir(), "s.twrec")
	out := &syncBuf{}
	s.Out, s.In, s.Record = out, dos.NewInput(), rec
	done := make(chan error, 1)
	go func() { done <- s.Run() }()
	play103d(t, out, s.In, done)
	if err := <-done; err != nil {
		t.Fatalf("game: %v", err)
	}
	if fi, err := os.Stat(rec); err == nil {
		t.Logf("recording: %d bytes", fi.Size())
	}

	r, err := replay.Open(rec)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	type chunk struct {
		At   int64  `json:"at_ms"`
		Data []byte `json:"data"`
	}
	var chunks []chunk
	var last time.Duration
	err = Replay(&Session{GameDir: t.TempDir()}, r, ReplayOptions{Output: func(at time.Duration, p []byte) {
		if at < last {
			t.Errorf("output time went back: %v after %v", at, last)
		}
		last = at
		// The clock moves at timer ticks: join the writes of one tick.
		if n := len(chunks); n > 0 && chunks[n-1].At == at.Milliseconds() {
			chunks[n-1].Data = append(chunks[n-1].Data, p...)
			return
		}
		chunks = append(chunks, chunk{at.Milliseconds(), bytes.Clone(p)})
	}})
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if last < time.Second {
		t.Fatalf("session lasted %v on the game's clock", last)
	}
	c := clip.New(clip.Options{From: last / 4, To: last / 4 * 3})
	for _, ch := range chunks {
		c.Write(time.Duration(ch.At)*time.Millisecond, ch.Data)
	}
	var gb bytes.Buffer
	if err := c.Encode(&gb); err != nil {
		t.Fatal(err)
	}
	size := gb.Len()
	g, err := gif.DecodeAll(&gb)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("session %v, %d writes; clip of %v: %d frames, %d bytes", last, len(chunks), last/2, len(g.Image), size)
	if g.Config.Width != 720 || g.Config.Height != 400 || len(g.Image) < 3 {
		t.Errorf("clip is %dx%d with %d frames", g.Config.Width, g.Config.Height, len(g.Image))
	}
	if os.Getenv("TWVAULT_CLIP_TESTDATA") != "" {
		var b bytes.Buffer
		for _, ch := range chunks {
			j, _ := json.Marshal(ch)
			b.Write(j)
			b.WriteByte('\n')
		}
		if err := os.WriteFile("../clip/testdata/103d_session.jsonl", b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
