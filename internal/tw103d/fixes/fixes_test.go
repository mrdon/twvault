package fixes

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/tw103d/ships"
)

// installed unpacks stock 1.03d (no setup run) and returns its directory.
func installed(t *testing.T) string {
	t.Helper()
	v, err := game.Lookup("1.03d")
	if err != nil {
		t.Fatal(err)
	}
	dirs := game.Dirs{Data: t.TempDir()}
	if err := dirs.Install(v, func(string) {}); err != nil {
		t.Fatal(err)
	}
	return dirs.GameDir(v)
}

func read(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	for _, f := range []string{"TW2002.EXE", "TW2002.OVR", "EXTERN.EXE"} {
		b, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			t.Fatal(err)
		}
		out[f] = b
	}
	return out
}

// The catalogue's rules (see the package doc): stable, well-formed IDs,
// and no two patches touching the same bytes, so fixes apply in any
// combination.
func TestCatalogue(t *testing.T) {
	idRE := regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	seen := map[string]bool{}
	type span struct {
		id       string
		from, to int
	}
	spans := map[string][]span{}
	for _, f := range catalogue() {
		if !idRE.MatchString(f.ID) || seen[f.ID] || f.Name == "" || f.About == "" || len(f.patches) == 0 {
			t.Errorf("fix %q: bad or duplicate ID, or incomplete", f.ID)
		}
		seen[f.ID] = true
		for _, p := range f.patches {
			file, from, to := p.span()
			for _, o := range spans[file] {
				if from < o.to && o.from < to {
					t.Errorf("%s and %s both patch %s at %#x", o.id, f.ID, file, from)
				}
			}
			spans[file] = append(spans[file], span{f.ID, from, to})
		}
	}
	// IDs that games have been made with: they must stay.
	for _, id := range []string{"negatives", "steal-holds", "colonists", "take-all", "path-walk", "cim-report", "hardware-max", RollingTurns, PortTrade, SingleStep} {
		if !seen[id] {
			t.Errorf("fix %q is gone; games made with it need it", id)
		}
	}
	// Each list holds its own kind; only bug fixes are a default.
	lists := map[Kind][]Fix{BugFix: All, Mode: Modes, Backport: Backports}
	if len(lists) != len(Kinds) {
		t.Errorf("kinds %v, lists for %d", Kinds, len(lists))
	}
	for k, list := range lists {
		if k.Title() == string(k) || len(Of(k)) != len(list) {
			t.Errorf("kind %q: no title, or Of lists %d of %d", k, len(Of(k)), len(list))
		}
		for _, f := range list {
			if f.Kind != k || KindOf(f.ID) != k || slices.Contains(IDs(), f.ID) != (k == BugFix) {
				t.Errorf("%q is kind %q in the %q list, default %v", f.ID, f.Kind, k, slices.Contains(IDs(), f.ID))
			}
		}
	}
	if KindOf("nope") != "" {
		t.Error("an unknown ID has a kind")
	}
}

func TestApply(t *testing.T) {
	dir := installed(t)
	stock := read(t, dir)
	if got, _ := Applied(dir); len(got) != 0 {
		t.Fatalf("stock programs have fixes %v", got)
	}

	if err := Apply(dir, IDs()); err != nil {
		t.Fatal(err)
	}
	if got, _ := Applied(dir); !slices.Equal(got, IDs()) {
		t.Fatalf("applied = %v", got)
	}
	fixed := read(t, dir)
	// Only the edits' bytes changed.
	for name, a := range stock {
		b := fixed[name]
		if len(a) != len(b) {
			t.Fatalf("%s changed length", name)
		}
		for i := range a {
			if a[i] == b[i] {
				continue
			}
			in := false
			for _, f := range All {
				for _, p := range f.patches {
					file, from, to := p.span()
					in = in || file == name && i >= from && i < to
				}
			}
			if !in {
				t.Fatalf("%s: byte %#x changed outside the edits", name, i)
			}
		}
	}

	// Again: a no-op.
	if err := Apply(dir, IDs()); err != nil {
		t.Fatal(err)
	}
	for f, b := range read(t, dir) {
		if !bytes.Equal(b, fixed[f]) {
			t.Errorf("%s changed by applying twice", f)
		}
	}
}

// The fixes stack on renamed ship classes, applied after them.
func TestApplyAfterRenames(t *testing.T) {
	dir := installed(t)
	if err := ships.PatchNames(dir, ships.Renames{1: "Zephyr Clipper"}); err != nil {
		t.Fatal(err)
	}
	if err := Apply(dir, []string{"take-all", "steal-holds"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := Applied(dir); !slices.Equal(got, []string{"steal-holds", "take-all"}) {
		t.Errorf("applied = %v", got)
	}
	if n, _ := ships.Names(dir); n[1] != "Zephyr Clipper" {
		t.Errorf("class 1 = %q", n[1])
	}
}

func TestApplyRefuses(t *testing.T) {
	dir := installed(t)
	if err := Apply(dir, []string{"nope"}); err == nil {
		t.Error("an unknown fix was accepted")
	}
	// A program with other bytes where a fix goes is left alone, and so
	// is every other file.
	exe := filepath.Join(dir, "TW2002.EXE")
	b, _ := os.ReadFile(exe)
	f, _ := Lookup("take-all")
	_, off, _ := f.patches[0].span()
	b[off] = 0x90
	os.WriteFile(exe, b, 0o644)
	before := read(t, dir)
	if err := Apply(dir, IDs()); !errors.Is(err, ErrNotStock) {
		t.Fatalf("err = %v", err)
	}
	for name, b := range read(t, dir) {
		if !bytes.Equal(b, before[name]) {
			t.Errorf("%s changed by a refused apply", name)
		}
	}
}

// Each mode applies on its own, changing only its bytes, and Applied
// names it.
func TestApplyMode(t *testing.T) {
	for _, m := range Modes {
		dir := installed(t)
		stock := read(t, dir)
		if err := Apply(dir, []string{m.ID}); err != nil {
			t.Fatal(err)
		}
		if got, _ := Applied(dir); !slices.Equal(got, []string{m.ID}) {
			t.Fatalf("%s: applied = %v", m.ID, got)
		}
		for name, b := range read(t, dir) {
			for i := range b {
				if b[i] == stock[name][i] {
					continue
				}
				in := false
				for _, p := range m.patches {
					file, from, to := p.span()
					in = in || file == name && i >= from && i < to
				}
				if !in {
					t.Fatalf("%s: %s byte %#x changed outside the mode", m.ID, name, i)
				}
			}
		}
	}
}
