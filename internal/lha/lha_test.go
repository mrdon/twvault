package lha

import (
	"testing"

	"github.com/mrdon/twvault/archives"
)

func TestCRC16(t *testing.T) {
	if got := crc16([]byte("123456789")); got != 0xBB3D {
		t.Fatalf("crc16 = %04x, want bb3d", got)
	}
}

func TestStoredRoundTrip(t *testing.T) {
	data := []byte("hello, lha")
	name := "HELLO.TXT"
	h := []byte{0, 0, '-', 'l', 'h', '0', '-'}
	le32 := func(v uint32) []byte { return []byte{byte(v), byte(v >> 8), byte(v >> 16), byte(v >> 24)} }
	h = append(h, le32(uint32(len(data)))...)
	h = append(h, le32(uint32(len(data)))...)
	h = append(h, le32(0x21860000)...)
	h = append(h, 0x20, 0, byte(len(name)))
	h = append(h, name...)
	c := crc16(data)
	h = append(h, byte(c), byte(c>>8))
	h[0] = byte(len(h) - 2)
	h[1] = headerSum(h[2:])
	arc := append([]byte("MZ stub padding"), h...)
	arc = append(arc, data...)
	arc = append(arc, 0)
	entries, err := Parse(arc)
	if err != nil || len(entries) != 1 || entries[0].Name != name {
		t.Fatalf("parse: %v %+v", err, entries)
	}
	got, err := entries[0].Decode()
	if err != nil || string(got) != string(data) {
		t.Fatalf("decode: %v %q", err, got)
	}
}

// TestArchive extracts a real lh5 SFX: the embedded TW2002 1.01.
func TestArchive(t *testing.T) {
	b, err := archives.FS.ReadFile("tw2002/2002V101.EXE")
	if err != nil {
		t.Fatal(err)
	}
	if !Is(b) {
		t.Fatal("not detected as LHA")
	}
	if err := Extract(b, t.TempDir()); err != nil {
		t.Fatal(err)
	}
}
