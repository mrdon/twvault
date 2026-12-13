package game

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/dos"
)

// A record TWRI rewrote in text mode, LFs (and an LF after a CR) in it
// included, comes back byte for byte.
func TestFixTW2v10Main(t *testing.T) {
	rec := make([]byte, tw2v10MainSize)
	for i := range rec {
		rec[i] = byte(i * 7)
	}
	copy(rec[0x40:], "\x0a\x03\r\n\x0a\x00")
	text := bytes.ReplaceAll(rec, []byte("\n"), []byte("\r\n"))
	dir := t.TempDir()
	path := filepath.Join(dir, "TWMAIN.DAT")
	if err := os.WriteFile(path, text, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := fixTW2v10Main(dir); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, rec) {
		t.Errorf("repaired record differs from the original")
	}
	// A record already right is left alone; one of another size is an
	// error, not a guess.
	if err := fixTW2v10Main(dir); err != nil {
		t.Errorf("fixing a good record: %v", err)
	}
	if err := os.WriteFile(path, rec[:100], 0o644); err != nil {
		t.Fatal(err)
	}
	if err := fixTW2v10Main(dir); err == nil {
		t.Error("a 100-byte TWMAIN.DAT was accepted")
	}
}

// Set up at 01:00:15, TWRI's galaxy puts a Cabal group in sector 778
// (0x30A), whose text-mode LF shifted the group count to 1538: TWMAINT
// then never finished (CI, December 2026). Setup must end, quickly, with
// the record its programs read.
func TestTW2v10CabalSectorLF(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the galaxy generator in the emulator")
	}
	v, err := Lookup("tw2-10.0")
	if err != nil {
		t.Fatal(err)
	}
	dirs := Dirs{Data: t.TempDir()}
	if err := dirs.Install(v, func(string) {}); err != nil {
		t.Fatal(err)
	}
	s := &Session{Version: v, GameDir: dirs.GameDir(v)}
	// The seed comes from the local time DOS shows, so this is the same
	// galaxy in any time zone.
	s.asOf = time.Date(2026, 12, 13, 1, 0, 15, 0, time.Local)
	s.Started = func(m *dos.Machine) {
		// Each takes under a hundred million instructions: fail fast
		// rather than at the unattended limit, minutes away.
		m.MaxInstructions = 1_000_000_000
	}
	if err := s.runSetup(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(s.GameDir, "TWMAIN.DAT"))
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != tw2v10MainSize {
		t.Errorf("TWMAIN.DAT is %d bytes, want %d", len(b), tw2v10MainSize)
	}
}
