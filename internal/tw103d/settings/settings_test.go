package settings

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/mrdon/twvault/internal/game"
)

func load(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The defaults are what a fresh BIGBANG leaves, as TEDIT showed them
// (the program fields are the stock program's: TestWriteProgram).
func TestDecodeBigBang(t *testing.T) {
	got := Decode(load(t, "bigbang.gen"))
	for k, want := range Defaults() {
		if f, _ := Lookup(k); f.Program {
			continue
		}
		if got[k] != want {
			t.Errorf("%s = %d, want %d", k, got[k], want)
		}
	}
}

// Writing what was typed into TEDIT's screen one gives the bytes TEDIT
// saved, apart from two fields it fills with defaults on any save.
func TestEncodeMatchesTEDIT(t *testing.T) {
	rec := load(t, "bigbang.gen")
	err := Encode(rec, Values{"turns_per_day": 99, "initial_fighters": 55, "initial_credits": 1234,
		"initial_holds": 33, "inactive_days": 45, "ferrengi_regen": 35,
		"ferrengi_move": 30, "alien_move": 30})
	if err != nil {
		t.Fatal(err)
	}
	want := load(t, "tedit-screen1.gen")
	// TEDIT also wrote its defaults for DesqView pacing (100) and the
	// sysop security level (102), which aren't exposed.
	copy(rec[100:104], want[100:104])
	if !bytes.Equal(rec, want) {
		t.Errorf("encoded record differs from TEDIT's")
	}
}

// Values written at the screen-two offsets were what TEDIT displayed.
func TestDecodeScreenTwo(t *testing.T) {
	got := Decode(load(t, "screen2-patched.gen"))
	want := Values{"ferrengi_move": 12, "alien_move": 17, "lock_aliases": 1, "show_stardock": 1, "turns_per_day": 99}
	for k, n := range want {
		if got[k] != n {
			t.Errorf("%s = %d, want %d", k, got[k], n)
		}
	}
}

// Values written at the other offsets were what TEDIT displayed.
func TestDecodeMorePatched(t *testing.T) {
	got := Decode(load(t, "more-patched.gen"))
	want := Values{"max_corp_members": 7, "max_planets_sector": 9, "colonist_regen": 751,
		"fedspace_ship_limit": 17, "photon_duration": 13}
	for k, n := range want {
		if got[k] != n {
			t.Errorf("%s = %d, want %d", k, got[k], n)
		}
	}
}

// gameDir is a game with the stock program and BIGBANG's general record.
func gameDir(t *testing.T) (dir string, data []byte) {
	t.Helper()
	v, err := game.Lookup("1.03d")
	if err != nil {
		t.Fatal(err)
	}
	dirs := game.Dirs{Data: t.TempDir()}
	if err := dirs.Install(v, func(string) {}); err != nil {
		t.Fatal(err)
	}
	dir = dirs.GameDir(v)
	data = append(load(t, "bigbang.gen"), make([]byte, 1000)...)
	if err := os.WriteFile(filepath.Join(dir, DataFile), data, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, data
}

func TestWriteRoundTrip(t *testing.T) {
	dir, data := gameDir(t)
	v := Values{"turns_per_day": 250, "show_stardock": 1, "initial_credits": 32767, "port_regen": 12}
	if err := Write(dir, v); err != nil {
		t.Fatal(err)
	}
	got, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	for k, n := range v {
		if got[k] != n {
			t.Errorf("%s = %d, want %d", k, got[k], n)
		}
	}
	if got["initial_holds"] != 20 || got["port_regen_days"] != 10 {
		t.Errorf("untouched field changed: %d, %d", got["initial_holds"], got["port_regen_days"])
	}
	after, _ := os.ReadFile(filepath.Join(dir, DataFile))
	if len(after) != len(data) || !bytes.Equal(after[recordSize:], data[recordSize:]) {
		t.Error("Write touched bytes past the general record")
	}
}

// Program fields patch the game's program: a game re-set to their stock
// values has the stock program back, and the general record never holds
// them.
func TestWriteProgram(t *testing.T) {
	dir, _ := gameDir(t)
	ovr := filepath.Join(dir, "TW2002.OVR")
	stock, _ := os.ReadFile(ovr)
	if err := Write(dir, Values{"port_regen": 20, "port_regen_days": 3}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(ovr); bytes.Equal(b, stock) {
		t.Fatal("the program wasn't patched")
	}
	rec, _ := os.ReadFile(filepath.Join(dir, DataFile))
	if !bytes.Equal(rec[:recordSize], load(t, "bigbang.gen")[:recordSize]) {
		t.Error("a program field changed the general record")
	}
	// Changing one keeps the other.
	if err := Write(dir, Values{"port_regen": 30}); err != nil {
		t.Fatal(err)
	}
	if got, _ := Read(dir); got["port_regen"] != 30 || got["port_regen_days"] != 3 {
		t.Errorf("read %d%%, %d days", got["port_regen"], got["port_regen_days"])
	}
	if err := Write(dir, Values{"port_regen": 5, "port_regen_days": 10}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(ovr); !bytes.Equal(b, stock) {
		t.Error("stock values left a patched program")
	}
}

// The login tax patches TW2002.EXE, reads back, and its stock value
// puts the stock program back.
func TestWriteLoginTax(t *testing.T) {
	dir, _ := gameDir(t)
	exe := filepath.Join(dir, "TW2002.EXE")
	stock, _ := os.ReadFile(exe)
	if got, _ := Read(dir); got["login_tax"] != 10 {
		t.Fatalf("stock reads %d%%", got["login_tax"])
	}
	if err := Write(dir, Values{"login_tax": 5}); err != nil {
		t.Fatal(err)
	}
	if got, _ := Read(dir); got["login_tax"] != 5 || got["port_regen"] != 5 {
		t.Errorf("read %d%% tax, %d%% regrowth", got["login_tax"], got["port_regen"])
	}
	if err := Write(dir, Values{"login_tax": 10}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); !bytes.Equal(b, stock) {
		t.Error("the stock tax left a patched program")
	}
}

func TestValidate(t *testing.T) {
	for _, v := range []Values{{"turns_per_day": 0}, {"initial_credits": 40000}, {"show_stardock": 2}, {"nope": 1}, {"port_regen": 101}, {"port_regen_days": 0}, {"login_tax": 100}} {
		if v.Validate() == nil {
			t.Errorf("%v accepted", v)
		}
	}
	if err := Defaults().Validate(); err != nil {
		t.Error(err)
	}
}
