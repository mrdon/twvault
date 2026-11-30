package game

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteTWNode(t *testing.T) {
	dir := t.TempDir()
	// BIGBANG writes a single local record for node 0.
	node0 := twNodeRecord(false, "")
	if err := os.WriteFile(filepath.Join(dir, twNodeFile), node0, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeTWNode(dir, 3); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, twNodeFile))
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 4*twNodeRecSize {
		t.Fatalf("size %d", len(b))
	}
	rec := func(n int) []byte { return b[n*twNodeRecSize : (n+1)*twNodeRecSize] }
	if !bytes.Equal(rec(0), node0) || !bytes.Equal(rec(1), node0) || !bytes.Equal(rec(2), node0) {
		t.Error("lower nodes should be local records")
	}
	r := rec(3)
	want := map[int]string{0x51: "\x09C:\\NODE3\\", 0x9B: "\x04DOOR", 0xA3: "\x0403F8"}
	for off, s := range want {
		if string(r[off:off+len(s)]) != s {
			t.Errorf("offset %#x = %q, want %q", off, r[off:off+len(s)], s)
		}
	}
	if r[0xA0] != 1 || r[0xA1] != 1 || r[0xA2] != 1 || r[0xA8] != 4 {
		t.Errorf("comm fields % X", r[0xA0:0xA9])
	}
	// Idempotent: a second call leaves the file unchanged.
	if err := writeTWNode(dir, 3); err != nil {
		t.Fatal(err)
	}
	if b2, _ := os.ReadFile(filepath.Join(dir, twNodeFile)); !bytes.Equal(b, b2) {
		t.Error("rewrite changed the file")
	}
}

func TestV3Versions(t *testing.T) {
	for _, id := range []string{"3.01", "3.02", "3.04", "3.05", "3.08", "3.09"} {
		v, err := Lookup(id)
		if err != nil {
			t.Fatal(err)
		}
		if !v.CPU386 || v.BeforeRun == nil || v.Tail != " TWNODE={node} MULTITASK=NO" {
			t.Errorf("%s: unexpected config %+v", id, v)
		}
	}
	if v, _ := Lookup("1.03d"); v.CPU386 {
		t.Error("1.03d should run on the default CPU")
	}
}
