package replays

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/events"
	_ "github.com/mrdon/twvault/internal/events/decoders" // 1.03d's decoder for the event stream
	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/replay"
)

// Chunk is screen output with when it was written, in milliseconds on
// the game's clock from the recording's start. The clock moves at timer
// ticks, so a chunk holds everything written in one tick.
type Chunk struct {
	At   int64  `json:"t"`
	Data []byte `json:"d"`
}

// Played is what one replay of a recording gives.
type Played struct {
	Duration time.Duration
	Moments  []Moment
	Screen   []Chunk
}

// Play replays the recording in file headless, in a scratch directory
// under workDir, and tags its highlights. A recording that doesn't
// replay exactly fails with *dos.DivergedError.
func Play(ctx context.Context, file, workDir string) (*Played, error) {
	r, err := replay.Open(file)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(workDir, "replay-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	start := r.Header().Start
	var mach *dos.Machine
	clock := func() time.Duration {
		if mach == nil {
			return 0
		}
		return mach.Now().Sub(start)
	}
	p := &Played{}
	tagger := NewTagger()
	lines := &lineWriter{f: func(line []byte) { tagger.Event(clock(), line) }}
	s := &game.Session{GameDir: dir, Events: events.New(lines, events.Options{})}
	finished := make(chan struct{})
	defer close(finished)
	s.Started = func(m *dos.Machine) {
		mach = m
		go func() {
			select {
			case <-ctx.Done():
				m.Stop()
			case <-finished:
			}
		}()
	}
	err = game.Replay(s, r, game.ReplayOptions{Output: func(at time.Duration, b []byte) {
		ms := at.Milliseconds()
		if n := len(p.Screen); n > 0 && p.Screen[n-1].At == ms {
			p.Screen[n-1].Data = append(p.Screen[n-1].Data, b...)
			return
		}
		p.Screen = append(p.Screen, Chunk{At: ms, Data: bytes.Clone(b)})
	}})
	s.Events.Close()
	if err != nil && !errors.Is(err, game.ErrReplayEnd) {
		return nil, fmt.Errorf("replay: %w", err)
	}
	p.Duration = clock()
	p.Moments = tagger.Moments(p.Duration)
	return p, nil
}

// lineWriter calls f with each whole line written to it.
type lineWriter struct {
	buf []byte
	f   func([]byte)
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			return len(p), nil
		}
		w.f(w.buf[:i])
		w.buf = w.buf[i+1:]
	}
}

// EncodeScreen packs timed output as gzipped JSON lines, the screen blob.
func EncodeScreen(cs []Chunk) ([]byte, error) {
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	enc := json.NewEncoder(gz)
	for _, c := range cs {
		if err := enc.Encode(c); err != nil {
			return nil, err
		}
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// DecodeScreen reads a screen blob.
func DecodeScreen(r io.Reader) ([]Chunk, error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	var out []Chunk
	sc := bufio.NewScanner(gz)
	sc.Buffer(nil, 4<<20)
	for sc.Scan() {
		var c Chunk
		if err := json.Unmarshal(sc.Bytes(), &c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, sc.Err()
}
