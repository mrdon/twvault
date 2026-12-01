package game

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestAddRegistered(t *testing.T) {
	keys := map[string]string{}
	for _, r := range registrations {
		keys[r.Env] = "KEY"
		for id := range r.IDs {
			if _, err := Lookup(id + "-reg"); err != nil { // not already added from the environment
				t.Cleanup(func() { delete(versions, id+"-reg") })
			}
		}
	}
	AddRegistered(keys)
	for _, r := range registrations {
		for id := range r.IDs {
			v, err := Lookup(id + "-reg")
			if err != nil {
				t.Fatal(err)
			}
			base, _ := Lookup(id)
			if v.Title() != base.Title()+" (registered)" || v.SeedID() != id || v.BeforeRun == nil || v.Game() != base.Game() {
				t.Errorf("%s: %q seed %q", v.ID, v.Title(), v.SeedID())
			}
			if base.SetupCheck != r.IDs[id] {
				t.Errorf("%s: registration writes %s, but its data file is %s", id, r.IDs[id], base.SetupCheck)
			}
		}
	}
}

func TestWriteTW1RegCode(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "TRADEWAR"), 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "TRADEWAR", "TWDATA.DAT")
	orig := bytes.Repeat([]byte{0xEE}, 0x100)
	orig[tw1RegOffset], orig[tw1RegOffset+1] = 1, ' ' // an empty code
	if err := os.WriteFile(p, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeTW1RegCode("K", "AB>C", "TRADEWAR/TWDATA.DAT")(dir, 1); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	want := append([]byte{}, orig...)
	copy(want[tw1RegOffset:], append([]byte{4, 'A', 'B', '>', 'C'}, make([]byte, tw1RegMax-4)...))
	if !bytes.Equal(got, want) {
		t.Errorf("TWDATA.DAT = % x\nwant          % x", got[tw1RegOffset-2:0xAA], want[tw1RegOffset-2:0xAA])
	}
	if err := writeTW1RegCode("K", string(make([]byte, tw1RegMax+1)), "TRADEWAR/TWDATA.DAT")(dir, 1); err == nil {
		t.Error("an over-long code was accepted")
	}
}
