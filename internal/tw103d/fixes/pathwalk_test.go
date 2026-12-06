package fixes

import (
	"errors"
	"testing"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/replay"
)

// testdata/extern-path-walk.twrec is a night's maintenance from a rival
// season that crashed: EXTERN towing a ship out of StarDock's sector
// (593) picked sector 87, next door, and its path check walked past it
// into next[0] (0xE5E5 in the machine's stale RAM, see
// Version.StaleRAM), then read sector -6683. Cut down to the files
// EXTERN opens, registration blanked (EXTERN doesn't read it).
func TestPathWalkInMaintenance(t *testing.T) {
	run := func(patch func(string) error) error {
		r, err := replay.Open("testdata/extern-path-walk.twrec")
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		s := &game.Session{GameDir: t.TempDir()}
		// Patched, it runs on live from where the recording ends.
		return game.Replay(s, r, game.ReplayOptions{Patch: patch, Fork: patch != nil})
	}

	// Stock: the recording, exactly, to its crash.
	var exit *game.ExitError
	if err := run(nil); !errors.As(err, &exit) || exit.Code != 100 {
		t.Fatalf("stock EXTERN: %v, want exit code 100", err)
	}

	// Fixed: the walk stops at sector 87, and EXTERN finishes the
	// night. (The recording was over at the crash; it runs on live.)
	err := run(func(dir string) error {
		// The recording has EXTERN but not TW2002.OVR: patch EXTERN alone.
		f, _ := Lookup("path-walk")
		fs := &files{dir: dir}
		for _, p := range f.patches {
			if file, _, _ := p.span(); file == "EXTERN.EXE" {
				if err := p.apply(fs); err != nil {
					return err
				}
			}
		}
		return fs.write()
	})
	if err != nil {
		t.Fatalf("fixed EXTERN: %v", err)
	}
}
