package fixes

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// oldStealHolds patches dir as games made before 12 December 2026 have
// it: the steal prompt cut to two digits, the fine's cwd left alone.
func oldStealHolds(t *testing.T, dir string) {
	t.Helper()
	setBytes(t, dir, ovrSteal+0xCCA, hexb("b80300"), hexb("b80200"))
}

func setBytes(t *testing.T, dir string, off int, was, now []byte) {
	t.Helper()
	p := filepath.Join(dir, "TW2002.OVR")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b[off:off+len(was)], was) {
		t.Fatalf("TW2002.OVR at %#x is % x, not % x", off, b[off:off+len(was)], was)
	}
	copy(b[off:], now)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func ovrAt(t *testing.T, dir string, off, n int) []byte {
	t.Helper()
	return read(t, dir)["TW2002.OVR"][off : off+n]
}

func TestUpgradeStealHolds(t *testing.T) {
	dir := installed(t)
	oldStealHolds(t, dir)
	ids := []string{"negatives", "steal-holds"}
	if err := Apply(dir, []string{"negatives"}); err != nil {
		t.Fatal(err)
	}
	others := read(t, dir)

	up, err := Upgrade(dir, ids)
	if err != nil || !up {
		t.Fatalf("Upgrade = %v, %v; want true", up, err)
	}
	if got := ovrAt(t, dir, ovrSteal+0xCCA, 3); !bytes.Equal(got, hexb("b80300")) {
		t.Errorf("the prompt's length is % x, want three digits back", got)
	}
	if got := ovrAt(t, dir, ovrSteal+0x1273, 1); !bytes.Equal(got, hexb("90")) {
		t.Errorf("the fine's cwd is % x, want nop", got)
	}
	applied, err := Applied(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(applied, "steal-holds") || !slices.Contains(applied, "negatives") {
		t.Errorf("applied = %v", applied)
	}
	// Only those bytes changed.
	after := read(t, dir)
	if !bytes.Equal(after["TW2002.EXE"], others["TW2002.EXE"]) {
		t.Error("TW2002.EXE changed")
	}
	diff := 0
	for i := range after["TW2002.OVR"] {
		if after["TW2002.OVR"][i] != others["TW2002.OVR"][i] {
			diff++
		}
	}
	if diff != 2 { // 02 -> 03, 99 -> 90
		t.Errorf("%d bytes of TW2002.OVR changed, want 2", diff)
	}

	// Again: already up to date, nothing written.
	if up, err := Upgrade(dir, ids); err != nil || up {
		t.Errorf("second Upgrade = %v, %v; want false", up, err)
	}
	if !bytes.Equal(read(t, dir)["TW2002.OVR"], after["TW2002.OVR"]) {
		t.Error("the second Upgrade changed TW2002.OVR")
	}
}

// A game whose fixes don't include steal-holds keeps whatever its OVR
// has, even AEDIT's prompt patch.
func TestUpgradeOnlyListedFixes(t *testing.T) {
	dir := installed(t)
	oldStealHolds(t, dir)
	was := read(t, dir)
	for _, ids := range [][]string{nil, {"negatives", "colonists"}} {
		if up, err := Upgrade(dir, ids); err != nil || up {
			t.Errorf("Upgrade(%v) = %v, %v; want false", ids, up, err)
		}
	}
	if !bytes.Equal(read(t, dir)["TW2002.OVR"], was["TW2002.OVR"]) {
		t.Error("TW2002.OVR changed")
	}
}

// A game made with the current fix has nothing to upgrade.
func TestUpgradeCurrent(t *testing.T) {
	dir := installed(t)
	if err := Apply(dir, IDs()); err != nil {
		t.Fatal(err)
	}
	was := read(t, dir)
	if up, err := Upgrade(dir, IDs()); err != nil || up {
		t.Errorf("Upgrade = %v, %v; want false", up, err)
	}
	if !bytes.Equal(read(t, dir)["TW2002.OVR"], was["TW2002.OVR"]) {
		t.Error("TW2002.OVR changed")
	}
}

// Bytes that are neither stock nor patched refuse the upgrade, and no
// file is written.
func TestUpgradeRefusesUnknownBytes(t *testing.T) {
	dir := installed(t)
	oldStealHolds(t, dir)
	setBytes(t, dir, ovrSteal+0x1273, hexb("99"), hexb("cc"))
	was := read(t, dir)
	if _, err := Upgrade(dir, []string{"steal-holds"}); !errors.Is(err, ErrNotStock) {
		t.Errorf("Upgrade err = %v, want ErrNotStock", err)
	}
	if !bytes.Equal(read(t, dir)["TW2002.OVR"], was["TW2002.OVR"]) {
		t.Error("TW2002.OVR changed")
	}
}
