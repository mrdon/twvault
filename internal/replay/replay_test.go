package replay

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/dos"
)

func TestRoundTrip(t *testing.T) {
	src := t.TempDir()
	os.MkdirAll(filepath.Join(src, "NODE1"), 0o755)
	os.WriteFile(filepath.Join(src, "TWDATA.DAT"), []byte("universe"), 0o644)
	os.WriteFile(filepath.Join(src, "NODE1", "DOOR.SYS"), []byte("COM1:\r\n"), 0o644)
	start := time.Date(2026, 12, 2, 12, 0, 0, 5, time.FixedZone("", -8*3600))
	h := Header{Game: "tw2002", Version: "1.03d", Player: "Tester", Node: 1, Start: start,
		Exe: "TW2002.EXE", Tail: " -DOOR", Path: `C:\NODE1`}
	path := filepath.Join(t.TempDir(), "s.twrec")
	w, err := Create(path, h, src)
	if err != nil {
		t.Fatal(err)
	}
	evs := []dos.JournalEvent{
		{Kind: dos.JTick, At: 4096, Time: start.UnixNano() + 55e6, Val: 0x12345678},
		{Kind: dos.JKeys, At: 5000, Keys: []uint32{'m', 0x10000 | 0x4800}},
		{Kind: dos.JPIT, At: 5000, Val: 0xFFFF},
		{Kind: dos.JTick, At: 9000, Time: start.UnixNano() + 110e6, Val: 7},
		{Kind: dos.JFileTime, At: 9001, Val: 0x5A215C00},
		{Kind: dos.JKeys, At: 9500, Keys: []uint32{}, Closed: true},
		{Kind: dos.JEnd, At: 9600},
	}
	for _, e := range evs {
		if err := w.Put(e); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	r, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	got := r.Header()
	if !got.Start.Equal(start) || got.Exe != h.Exe || got.Format != Format || got.DirSHA256 == "" {
		t.Errorf("header = %+v", got)
	}
	if _, off := got.Start.Zone(); off != -8*3600 {
		t.Errorf("start lost its offset: %v", got.Start)
	}
	for i, want := range evs {
		e, err := r.Next()
		if err != nil {
			t.Fatalf("event %d: %v", i, err)
		}
		if len(e.Keys) == 0 && len(want.Keys) == 0 {
			e.Keys, want.Keys = nil, nil // empty either way
		}
		if !reflect.DeepEqual(e, want) {
			t.Errorf("event %d = %+v, want %+v", i, e, want)
		}
	}
	if _, err := r.Next(); err != io.EOF {
		t.Errorf("after the end: %v", err)
	}
	dst := t.TempDir()
	if err := r.Restore(dst); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "NODE1", "DOOR.SYS")); string(b) != "COM1:\r\n" {
		t.Errorf("restored DOOR.SYS = %q", b)
	}
}

// A recording cut off mid-event (the process died) reads up to its last
// whole event.
func TestTruncated(t *testing.T) {
	src := t.TempDir()
	path := filepath.Join(t.TempDir(), "s.twrec")
	w, err := Create(path, Header{Version: "1.03d", Start: time.Now()}, src)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 1000 {
		w.Put(dos.JournalEvent{Kind: dos.JTick, At: uint64(i+1) * 4096, Time: int64(i) * 55e6})
	}
	w.flush()
	st, _ := os.Stat(path)
	os.Truncate(path, st.Size()-3)
	r, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	n := 0
	for {
		if _, err := r.Next(); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		n++
	}
	if n == 0 || n > 1000 {
		t.Errorf("read %d events", n)
	}
	w.f.Close()
}
