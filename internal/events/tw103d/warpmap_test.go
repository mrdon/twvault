package tw103d

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/tw103d/twdata"
)

// gameDir is a game directory holding census's BIGBANG universe.
func gameDir(t *testing.T) string {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "..", "tw103d", "census", "testdata", "TWDATA.DAT.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, twdata.DataFile), b, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// The decoder sends the universe's warps once, with the first turn.
// Every BIGBANG universe links Sol (1) to 2..7, and warps go both ways
// often enough that most of the map is symmetric.
func TestWarpMap(t *testing.T) {
	dir := gameDir(t)
	d := newFor(events.Session{Version: "1.03d", Player: "Nobody", Dir: dir})
	var maps []*events.WarpMap
	for seq := range 3 {
		for _, e := range d.Turn(&events.Turn{Seq: int64(seq + 1), Text: "x"}) {
			if m, ok := e.(*events.WarpMap); ok {
				maps = append(maps, m)
			}
		}
	}
	if len(maps) != 1 {
		t.Fatalf("got %d warp maps, want 1", len(maps))
	}
	m := maps[0]
	if len(m.Warps) != twdata.MaxSectors || m.Source != events.SourceFile {
		t.Fatalf("map: %d sectors, source %q", len(m.Warps), m.Source)
	}
	if !slices.Equal(m.Warps[0], []int{2, 3, 4, 5, 6, 7}) {
		t.Errorf("Sol's warps: %v", m.Warps[0])
	}
	links, back := 0, 0
	for i, ws := range m.Warps {
		if len(ws) == 0 || len(ws) > 6 {
			t.Errorf("sector %d: %v", i+1, ws)
		}
		for _, w := range ws {
			links++
			if slices.Contains(m.Warps[w-1], i+1) {
				back++
			}
		}
	}
	if back < links*3/4 {
		t.Errorf("only %d of %d warps go both ways: not warps?", back, links)
	}
	// No game directory: no map.
	d = newFor(events.Session{Version: "1.03d", Player: "Nobody"})
	for _, e := range d.Turn(&events.Turn{Seq: 1}) {
		if _, ok := e.(*events.WarpMap); ok {
			t.Error("a warp map without a game directory")
		}
	}
}

// The warp_map action sends the map again, typing nothing, at any
// prompt: for a client that came in after the first turn.
func TestWarpMapAction(t *testing.T) {
	var buf bytes.Buffer
	l := events.New(&buf, events.Options{})
	var typed []string
	l.SetInput(func(p []byte) { typed = append(typed, string(p)) })
	l.Start(events.Session{Version: "1.03d", Player: "Nobody", Dir: gameDir(t)}, 1)
	l.Output([]byte("Do you want to pay it? (Y/N) "))
	l.Waiting()
	l.Command([]byte(`{"type":"do","id":"m1","action":"warp_map"}`))
	l.Waiting()
	l.Exit()
	var maps, dones int
	for _, line := range bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n")) {
		var e struct {
			Type  string  `json:"type"`
			ID    string  `json:"id"`
			OK    bool    `json:"ok"`
			Warps [][]int `json:"warps"`
		}
		if err := json.Unmarshal(line, &e); err != nil {
			t.Fatal(err)
		}
		switch e.Type {
		case events.TypeWarpMap:
			maps++
			if len(e.Warps) != twdata.MaxSectors || !slices.Equal(e.Warps[0], []int{2, 3, 4, 5, 6, 7}) {
				t.Errorf("warp map %d: %d sectors", maps, len(e.Warps))
			}
		case events.TypeDone:
			dones++
			if e.ID != "m1" || !e.OK {
				t.Errorf("done: %s", line)
			}
		case events.TypeError:
			t.Errorf("error: %s", line)
		}
	}
	if maps != 2 || dones != 1 || len(typed) != 0 {
		t.Errorf("%d maps, %d dones, typed %q", maps, dones, typed)
	}
	// A game whose warps can't be read refuses it.
	if _, err := newActions().New("warp_map", []byte(`{}`)); err == nil {
		t.Error("warp_map without a map: no error")
	}
}
