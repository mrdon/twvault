package census

import (
	"compress/gzip"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mrdon/twvault/internal/tw103d/twdata"
)

func data(t *testing.T) []byte {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", DataFile+".gz"))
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
	return b
}

// The traders of testdata as they stand: good (from what they did
// mapping the files), and neither has been destroyed.
func TestRecords(t *testing.T) {
	b := data(t)
	got, err := Records(b)
	if err != nil {
		t.Fatal(err)
	}
	want := []Record{{Index: 2, Alignment: 1340}, {Index: 3, Alignment: 353}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("records = %+v", got)
	}
	// Krell destroyed by Zed: the game counts it and names the killer;
	// the Ferrengi are -1.
	at := int(twdata.Players.Offset(3))
	binary.LittleEndian.PutUint16(b[at+twdata.PlayerBlownUp:], 2)
	binary.LittleEndian.PutUint16(b[at+twdata.PlayerKilledBy:], 2)
	binary.LittleEndian.PutUint16(b[int(twdata.Players.Offset(2))+twdata.PlayerKilledBy:], 0xffff)
	got, _ = Records(b)
	if got[1].BlownUp != 2 || got[1].KilledBy != 2 || got[0].KilledBy != -1 {
		t.Errorf("after the kill: %+v", got)
	}
	if _, err := Records(make([]byte, 1000)); err == nil {
		t.Error("read a short file")
	}
}

// Every sector warps somewhere, and sector 1's warps lead back to it
// (FedSpace's are two-way).
func TestWarps(t *testing.T) {
	w, err := Warps(data(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(w) != Sectors+1 || len(w[0]) != 0 {
		t.Fatalf("%d sectors", len(w))
	}
	for s := 1; s <= Sectors; s++ {
		if len(w[s]) == 0 {
			t.Errorf("sector %d has no warps", s)
		}
	}
	for _, to := range w[1] {
		back := false
		for _, x := range w[to] {
			back = back || x == 1
		}
		if !back {
			t.Errorf("%d doesn't warp back to 1: %v", to, w[to])
		}
	}
	t.Logf("sector 1: %v", w[1])
}
