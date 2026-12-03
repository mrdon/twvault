package settings

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func load(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The defaults are what a fresh BIGBANG leaves, as TEDIT showed them.
func TestDecodeBigBang(t *testing.T) {
	got := Decode(load(t, "bigbang.gen"))
	for k, want := range Defaults() {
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

func TestWriteRoundTrip(t *testing.T) {
	dir := t.TempDir()
	data := append(load(t, "bigbang.gen"), make([]byte, 1000)...)
	if err := os.WriteFile(filepath.Join(dir, DataFile), data, 0o644); err != nil {
		t.Fatal(err)
	}
	v := Values{"turns_per_day": 250, "show_stardock": 1, "initial_credits": 32767}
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
	if got["initial_holds"] != 20 {
		t.Errorf("untouched field changed: %d", got["initial_holds"])
	}
	after, _ := os.ReadFile(filepath.Join(dir, DataFile))
	if len(after) != len(data) || !bytes.Equal(after[recordSize:], data[recordSize:]) {
		t.Error("Write touched bytes past the general record")
	}
}

func TestValidate(t *testing.T) {
	for _, v := range []Values{{"turns_per_day": 0}, {"initial_credits": 40000}, {"show_stardock": 2}, {"nope": 1}} {
		if v.Validate() == nil {
			t.Errorf("%v accepted", v)
		}
	}
	if err := Defaults().Validate(); err != nil {
		t.Error(err)
	}
}
