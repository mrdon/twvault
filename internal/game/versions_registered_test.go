package game

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddRegistered(t *testing.T) {
	keys := map[string]string{}
	for _, env := range RegKeyEnvs() {
		keys[env] = "KEY"
	}
	for _, r := range registrations {
		for id := range r.IDs {
			if _, err := Lookup(id + "-reg"); err != nil { // not already added from the environment
				t.Cleanup(func() { delete(versions, id+"-reg") })
			}
		}
	}
	AddRegistered(keys)
	for _, r := range registrations {
		for id, file := range r.IDs {
			v, err := Lookup(id + "-reg")
			if err != nil {
				t.Fatal(err)
			}
			base, _ := Lookup(id)
			if v.Title() != base.Title()+" (registered)" || v.SeedID() != id || v.BeforeRun == nil || v.Game() != base.Game() {
				t.Errorf("%s: %q seed %q", v.ID, v.Title(), v.SeedID())
			}
			if file != base.SetupCheck && file != "TWCFIG.DAT" {
				t.Errorf("%s: registration writes %s, but its data file is %s", id, file, base.SetupCheck)
			}
		}
	}
}

func TestAddRegisteredNeedsAllVars(t *testing.T) {
	if _, err := Lookup("2ba-reg"); err == nil {
		t.Skip("registered from the environment")
	}
	AddRegistered(map[string]string{"TW_2X_KEY": "KEY"}) // no TW_2X_NAME
	if _, err := Lookup("2ba-reg"); err == nil {
		delete(versions, "2ba-reg")
		t.Error("2ba-reg added without a BBS name")
	}
}

func TestWriteTW1RegCode(t *testing.T) {
	p := filepath.Join(t.TempDir(), "TWDATA.DAT")
	orig := bytes.Repeat([]byte{0xEE}, 0x100)
	orig[tw1RegOffset], orig[tw1RegOffset+1] = 1, ' ' // an empty code
	if err := os.WriteFile(p, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeTW1RegCode(p, []string{"AB>C"}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	want := append([]byte{}, orig...)
	copy(want[tw1RegOffset:], append([]byte{4, 'A', 'B', '>', 'C'}, make([]byte, tw1RegMax-4)...))
	if !bytes.Equal(got, want) {
		t.Errorf("TWDATA.DAT = % x\nwant          % x", got[tw1RegOffset-2:0xAA], want[tw1RegOffset-2:0xAA])
	}
	if err := writeTW1RegCode(p, []string{strings.Repeat("S", tw1RegMax+1)}); err == nil || strings.Contains(err.Error(), "SSS") {
		t.Errorf("over-long code: %v (want an error that doesn't quote it)", err)
	}
}

func TestWriteTW2RegCode(t *testing.T) {
	p := filepath.Join(t.TempDir(), "TWCFIG.DAT")
	orig := bytes.Repeat([]byte{0xEE}, v2CfigSize) // BIGBANG's settings
	if err := os.WriteFile(p, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeTW2RegCode(p, []string{"My BBS", "C0DE\\X"}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	want := append([]byte{}, orig...)
	putPString(want[tw2NameOffset:tw2NameOffset+1+tw2NameMax], "My BBS")
	clear(want[tw2NameOffset+1+len("My BBS") : tw2NameOffset+1+tw2NameMax])
	putPString(want[tw2SysopOffset:tw2SysopOffset+1+tw2SysopMax], sysopName)
	clear(want[tw2SysopOffset+1+len(sysopName) : tw2SysopOffset+1+tw2SysopMax])
	putPString(want[tw2CodeOffset:tw2CodeOffset+1+tw2CodeMax], "C0DE\\X")
	clear(want[tw2CodeOffset+1+len("C0DE\\X") : tw2CodeOffset+1+tw2CodeMax])
	if !bytes.Equal(got, want) {
		t.Errorf("TWCFIG.DAT =\n% x\nwant\n% x", got, want)
	}
	if got[tw2CodeOffset+1+tw2CodeMax] != 0xEE {
		t.Error("the setting after the code was overwritten")
	}
}
