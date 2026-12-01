package game

import (
	"os"
	"path/filepath"
	"testing"
)

// TestToolProgramsInstalled installs every version with sysop tools and
// checks each tool's program is there. Ultimate Universe's programs come
// out of a self-extractor its setup runs.
func TestToolProgramsInstalled(t *testing.T) {
	if testing.Short() {
		t.Skip("installs every version")
	}
	for _, v := range All() {
		if len(v.Tools) == 0 {
			continue
		}
		t.Run(v.ID, func(t *testing.T) {
			t.Parallel()
			dirs := Dirs{Data: t.TempDir()}
			if err := dirs.Install(v, func(string) {}); err != nil {
				t.Fatalf("install: %v", err)
			}
			keys := map[string]bool{}
			for _, tl := range v.Tools {
				if keys[tl.Key] {
					t.Errorf("duplicate tool key %q", tl.Key)
				}
				keys[tl.Key] = true
				if _, err := os.Stat(filepath.Join(dirs.GameDir(v), tl.Exe)); err != nil && v.ID != "uu-2.04" {
					t.Errorf("tool %s: %v", tl.Key, err)
				} else if err != nil {
					t.Logf("tool %s: %s comes from setup", tl.Key, tl.Exe)
				}
			}
		})
	}
}

func TestEveryVersionCredited(t *testing.T) {
	for _, v := range All() {
		// The latest is TWGS-era TradeWars 2002 (TWGS 2.20b, 2012).
		if v.Year < 1986 || v.Year > 2012 || v.Author == "" {
			t.Errorf("%s: year %d, author %q", v.ID, v.Year, v.Author)
		}
	}
}
