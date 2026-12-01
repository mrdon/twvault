package game

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestAddRegistered(t *testing.T) {
	if _, err := Lookup("1.03d-reg"); err != nil { // not already added from the environment
		t.Cleanup(func() {
			for _, id := range registrable {
				delete(versions, id+"-reg")
			}
		})
	}
	AddRegistered("KEY")
	for _, id := range registrable {
		v, err := Lookup(id + "-reg")
		if err != nil {
			t.Fatal(err)
		}
		base, _ := Lookup(id)
		if v.Title() != base.Title()+" (registered)" || v.SeedID() != id || v.BeforeRun == nil || v.Game() != base.Game() {
			t.Errorf("%s: %q seed %q", v.ID, v.Title(), v.SeedID())
		}
	}
}

func TestWriteTW1RegCode(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "TWDATA.DAT")
	orig := bytes.Repeat([]byte{0xEE}, 0x100)
	orig[tw1RegOffset], orig[tw1RegOffset+1] = 1, ' ' // an empty code
	if err := os.WriteFile(p, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeTW1RegCode("AB>C")(dir, 1); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	want := append([]byte{}, orig...)
	copy(want[tw1RegOffset:], append([]byte{4, 'A', 'B', '>', 'C'}, make([]byte, tw1RegMax-4)...))
	if !bytes.Equal(got, want) {
		t.Errorf("TWDATA.DAT = % x\nwant          % x", got[tw1RegOffset-2:0xAA], want[tw1RegOffset-2:0xAA])
	}
	if err := writeTW1RegCode(string(make([]byte, tw1RegMax+1)))(dir, 1); err == nil {
		t.Error("an over-long code was accepted")
	}
}
