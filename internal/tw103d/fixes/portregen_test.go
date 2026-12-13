package fixes

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRegrowBlockLayout(t *testing.T) {
	if len(regrowPatched) != len(regrowStock) || len(regrowStock) != 0x4B9D8-ovrRegrow {
		t.Fatalf("block sizes %d, %d", len(regrowPatched), len(regrowStock))
	}
	// The far calls stay put, their segment words (the fixups) as they
	// were.
	for _, at := range []int{0x4B9A7, 0x4B9C2} {
		i := at - ovrRegrow
		if regrowPatched[i] != 0x9a || !bytes.Equal(regrowPatched[i+3:i+5], regrowStock[i+3:i+5]) {
			t.Errorf("call at %#x moved or changed segment", at)
		}
	}
}

// Every value in range encodes, and reads back as itself.
func TestRegrowRoundTrip(t *testing.T) {
	for p := 0; p <= MaxPortRegenPercent; p++ {
		for _, d := range []int{1, 2, 7, 10, 33, MaxPortRegenDays} {
			r := PortRegen{p, d}
			got, err := readRegrow(regrowBlock(r))
			if err != nil || got != r {
				t.Fatalf("%v read back as %v, %v", r, got, err)
			}
		}
	}
}

// 100% is d * 20 (10 with the loop's 0.5), 0% a Real zero, and the cap a
// whole number, all exact.
func TestRegrowConstants(t *testing.T) {
	for _, c := range []struct {
		r    PortRegen
		offs [3]int
		want []byte
	}{
		{PortRegen{100, 10}, regrowWords.k, []byte{0x85, 0, 0, 0, 0, 0x20}},
		{PortRegen{10, 10}, regrowWords.k, []byte{0x82, 0, 0, 0, 0, 0}},
		{PortRegen{0, 10}, regrowWords.k, make([]byte, 6)},
		{PortRegen{10, 10}, regrowWords.cap, []byte{0x84, 0, 0, 0, 0, 0x20}},
		{PortRegen{10, 3}, regrowWords.cap2, []byte{0x82, 0, 0, 0, 0, 0x40}},
	} {
		if got := getWords(regrowBlock(c.r), c.offs); !bytes.Equal(got, c.want) {
			t.Errorf("%v: % x, want % x", c.r, got, c.want)
		}
	}
}

// The real program has the stock block, takes the patch on top of every
// patch set, and goes back to byte for byte what it was.
func TestPortRegenOnProgram(t *testing.T) {
	dir := installed(t)
	if r, err := ReadPortRegen(dir); err != nil || r != StockPortRegen {
		t.Fatalf("stock program reads %v, %v", r, err)
	}
	var all []string
	for _, f := range catalogue() {
		all = append(all, f.ID)
	}
	if err := Apply(dir, all); err != nil {
		t.Fatal(err)
	}
	before := read(t, dir)["TW2002.OVR"]
	for _, r := range []PortRegen{{20, 10}, {7, 4}, StockPortRegen} {
		if err := SetPortRegen(dir, r); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(read(t, dir)["TW2002.OVR"], before) {
		t.Error("back to stock regrowth changed the program")
	}
}

// No patch set touches the block, so a game can have both.
func TestRegrowClearOfPatchSets(t *testing.T) {
	for _, f := range catalogue() {
		for _, p := range append(f.patches, f.upgrades...) {
			file, from, to := p.span()
			if file == "TW2002.OVR" && from < ovrRegrow+len(regrowStock) && to > ovrRegrow {
				t.Errorf("%s patches %#x-%#x, in the regrowth block", f.ID, from, to)
			}
		}
	}
}

func regrowGame(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	b := make([]byte, ovrRegrow+len(regrowStock)+16)
	copy(b[ovrRegrow:], regrowStock)
	if err := os.WriteFile(filepath.Join(dir, "TW2002.OVR"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// Patching, re-patching to another value and back to stock all work, and
// stock gives back the stock file.
func TestSetPortRegen(t *testing.T) {
	dir := regrowGame(t)
	ovr := filepath.Join(dir, "TW2002.OVR")
	stock, _ := os.ReadFile(ovr)
	for _, r := range []PortRegen{{10, 10}, {20, 3}, {0, 10}, StockPortRegen} {
		if err := SetPortRegen(dir, r); err != nil {
			t.Fatal(err)
		}
		got, err := ReadPortRegen(dir)
		if err != nil || got != r {
			t.Fatalf("set %v, read %v, %v", r, got, err)
		}
	}
	if after, _ := os.ReadFile(ovr); !bytes.Equal(after, stock) {
		t.Error("back to stock is not the stock file")
	}
	if err := SetPortRegen(dir, PortRegen{101, 10}); err == nil {
		t.Error("101% accepted")
	}
	b := bytes.Clone(stock)
	b[ovrRegrow+1] ^= 0xff
	if err := os.WriteFile(ovr, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SetPortRegen(dir, PortRegen{10, 10}); !errors.Is(err, ErrNotStock) {
		t.Errorf("foreign bytes: %v", err)
	}
}
