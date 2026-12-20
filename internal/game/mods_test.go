package game

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/mrdon/twvault/internal/dos"
)

// Every mod's archive is embedded with the listed checksum and holds the
// files it installs; the games it lists exist; and its conflicts name
// real mods.
func TestModsRegistered(t *testing.T) {
	for _, m := range AllMods() {
		dir := t.TempDir()
		s := &Session{GameDir: dir}
		if err := s.unpackMod(m, func(string) {}); err != nil {
			t.Errorf("%s: %v", m.ID, err)
		}
		for _, g := range m.Games {
			if _, err := Lookup(g); err != nil {
				t.Errorf("%s lists unknown game %s", m.ID, g)
			}
		}
		for _, c := range m.Conflicts {
			if _, err := LookupMod(c); err != nil {
				t.Errorf("%s conflicts with unknown mod %s", m.ID, c)
			}
		}
		if m.Hooks() == "" {
			t.Errorf("%s never runs", m.ID)
		}
		if m.URL == "" && !m.Builtin() {
			t.Errorf("%s has no download URL", m.ID)
		}
	}
}

func TestCheckMods(t *testing.T) {
	v, _ := Lookup("1.03d")
	if ms, err := CheckMods(v, []string{"roamsd", "ROAMSD", "twbank"}); err != nil || len(ms) != 2 {
		t.Errorf("CheckMods = %v, %v; want roamsd and twbank", ms, err)
	}
	if _, err := CheckMods(v, []string{"romulan", "hooman"}); err == nil {
		t.Error("romulan and hooman both rewrite the Ferrengi: want a conflict")
	}
	v2, _ := Lookup("2b8")
	if _, err := CheckMods(v2, []string{"roamsd"}); err == nil {
		t.Error("roamsd only knows the 1.03 data files")
	}
	if _, err := CheckMods(v, []string{"nosuch"}); err == nil {
		t.Error("want an error for an unknown mod")
	}
}

// base103d is a 1.03d game, set up and maintained once for all the mod
// tests; each copies it.
var base103d struct {
	once sync.Once
	dir  string
	err  error
}

func TestMain(m *testing.M) {
	code := m.Run()
	if base103d.dir != "" {
		os.RemoveAll(base103d.dir)
	}
	removePreparedGames()
	os.Exit(code)
}

// modGame returns a session on a fresh copy of a 1.03d game.
func modGame(t *testing.T) *Session {
	t.Helper()
	if testing.Short() {
		t.Skip("creates a 1.03d universe")
	}
	v, _ := Lookup("1.03d")
	base103d.once.Do(func() {
		base103d.dir, base103d.err = os.MkdirTemp("", "twmods")
		if base103d.err != nil {
			return
		}
		d := Dirs{Data: base103d.dir}
		if base103d.err = copyPrepared(v, d.GameDir(v)); base103d.err != nil {
			return
		}
		s := &Session{Version: v, GameDir: d.GameDir(v), Caller: Caller{Name: "Tester", Node: 1}}
		if base103d.err = s.Prepare(func(string) {}); base103d.err != nil {
			return
		}
		// A trader, made by playing: the mods only touch players the
		// game itself created.
		base103d.err = errors.New("the base game's session failed") // if play103d stops the test
		out := &syncBuf{}
		s.Out, s.In = out, dos.NewInput()
		done := make(chan error, 1)
		go func() { done <- s.Run() }()
		play103d(t, out, s.In, done)
		base103d.err = <-done
	})
	if base103d.err != nil {
		t.Fatal(base103d.err)
	}
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(filepath.Join(base103d.dir, v.ID))); err != nil {
		t.Fatal(err)
	}
	return &Session{Version: v, GameDir: dir, Caller: Caller{Name: "Tester", Node: 1}}
}

// enable installs and enables the mods on s's game.
func enable(t *testing.T, s *Session, ids ...string) {
	t.Helper()
	if err := s.SetMods(ids, func(string) {}); err != nil {
		t.Fatal(err)
	}
}

// nightly runs the enabled mods' daily steps, failing on any error.
func nightly(t *testing.T, s *Session) {
	t.Helper()
	if err := s.runMods(dailyHook, nil); err != nil {
		t.Fatal(err)
	}
}

// The 1.03 data files (TWFILES2.TXT; offsets 0-based here).
type twFile struct {
	t *testing.T
	b []byte
}

func readTW(t *testing.T, s *Session, name string) twFile {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(s.GameDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return twFile{t, b}
}

func (f twFile) int(off int) int { return int(int16(binary.LittleEndian.Uint16(f.b[off:]))) }
func (f twFile) put(off, v int)  { binary.LittleEndian.PutUint16(f.b[off:], uint16(int16(v))) }

func (f twFile) write(s *Session, name string) {
	if err := os.WriteFile(filepath.Join(s.GameDir, name), f.b, 0o644); err != nil {
		f.t.Fatal(err)
	}
}

const (
	twSectors     = 1000
	twStarDockOff = 90
)

func sectorOff(n int) int { return n*126 + 19026 }
func playerOff(n int) int { return n * 126 }

// sectorFighters maps each sector with fighters to their count.
func sectorFighters(f twFile) map[int]int {
	out := map[int]int{}
	for n := 1; n <= twSectors; n++ {
		if c := f.int(sectorOff(n) + 104); c != 0 {
			out[n] = c
		}
	}
	return out
}

// newFighters returns the sectors whose fighters changed between a and b.
func newFighters(a, b twFile) []int {
	fa, fb := sectorFighters(a), sectorFighters(b)
	var out []int
	for n, c := range fb {
		if fa[n] != c {
			out = append(out, n)
		}
	}
	return out
}

// real48 decodes a Turbo Pascal 6-byte Real.
func real48(b []byte) float64 {
	if b[0] == 0 {
		return 0
	}
	m := uint64(b[1]) | uint64(b[2])<<8 | uint64(b[3])<<16 | uint64(b[4])<<24 | uint64(b[5]&0x7F)<<32
	v := (1 + float64(m)/(1<<39)) * math.Pow(2, float64(int(b[0])-129))
	if b[5]&0x80 != 0 {
		v = -v
	}
	return v
}

// putReal48 encodes a positive whole number as a Turbo Pascal Real.
func putReal48(b []byte, v float64) {
	frac, exp := math.Frexp(v) // v = frac * 2^exp, frac in [0.5, 1)
	m := uint64((frac*2 - 1) * (1 << 39))
	b[0] = byte(exp - 1 + 129)
	for i := 1; i <= 5; i++ {
		b[i] = byte(m >> (8 * (i - 1)))
	}
	b[5] &= 0x7F
}

func logHas(t *testing.T, s *Session, text string) bool {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(s.GameDir, "TWGAME.LOG"))
	return bytes.Contains(b, []byte(text))
}

func TestModRoamingStarDock(t *testing.T) {
	s := modGame(t)
	enable(t, s, "roamsd")
	before := readTW(t, s, "TWDATA.DAT")
	nightly(t, s)
	after := readTW(t, s, "TWDATA.DAT")
	from, to := before.int(twStarDockOff), after.int(twStarDockOff)
	if from == to {
		t.Fatalf("the StarDock stayed in sector %d", from)
	}
	port := before.int(sectorOff(from) + 96)
	if got := after.int(sectorOff(to) + 96); got != port || after.int(sectorOff(from)+96) != 0 {
		t.Errorf("StarDock (port %d) moved %d -> %d, but sector %d has port %d and %d has %d",
			port, from, to, to, got, from, after.int(sectorOff(from)+96))
	}
	if to <= 10 {
		t.Errorf("moved into FedSpace (sector %d)", to)
	}
	t.Logf("StarDock moved from sector %d to %d", from, to)
}
