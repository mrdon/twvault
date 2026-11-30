package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV2NodeRecord(t *testing.T) {
	dir := t.TempDir()
	if err := v2NodeSetup(v2ANodeSize)(dir, 2); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "TWNODE.DAT"))
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 3*v2ANodeSize {
		t.Fatalf("size %d, want %d", len(b), 3*v2ANodeSize)
	}
	r := b[2*v2ANodeSize:]
	if got := string(r[0x52 : 0x52+r[0x51]]); got != `C:\NODE2\` {
		t.Errorf("drop path %q", got)
	}
	if got := string(r[0x9C : 0x9C+r[0x9B]]); got != "DOOR" {
		t.Errorf("drop type %q", got)
	}
	if r[0xA1] != 1 || r[0xA2] != 1 || r[0xA8] != 4 || string(r[0xA4:0xA8]) != "03F8" {
		t.Errorf("port fields % X", r[0xA0:0xAD])
	}
	if b[v2ANodeSize+0xA1] != 0 {
		t.Error("node 1 should be left inactive")
	}
}

func TestDorinfo(t *testing.T) {
	lines := strings.Split(strings.TrimSuffix(Dorinfo(Caller{Name: "Test Player", Minutes: 60}), "\r\n"), "\r\n")
	if len(lines) != 13 || lines[3] != "COM1" || lines[6] != "TEST" || lines[7] != "PLAYER" || lines[11] != "60" {
		t.Fatalf("unexpected DORINFO1.DEF: %q", lines)
	}
}
