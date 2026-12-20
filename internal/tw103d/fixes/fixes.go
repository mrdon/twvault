// Package fixes patches TradeWars 2002 v1.03d: bug fixes, starting
// with the four "code patches" of the period sysop tool AEDIT (Jason
// Boyd, 1992-93), and opt-in changes to how the game plays. AEDIT's
// patched build is lost, so its patches were found again in the 1.03d
// programs on the emulator; docs/tw103d-edits.md has the details.
//
// Every patch set has a Kind, which is how the sysop sees it and how a
// game gets it:
//
//   - BugFix (All, catalogue.go): a bug in 1.03d as shipped. New games
//     get every one by default (IDs).
//   - Mode (Modes, catalogue.go): a different game, such as rolling
//     turns. Opt-in.
//   - Backport (Backports, backports.go): a behaviour taken from a later
//     official TradeWars version. Opt-in.
//
// A new category (our own new features, say) is a new Kind and list.
// Lookup, Check, Apply and Applied know every kind; IDs lists bug fixes
// only. To add a patch set:
//
//   - Append a Fix with a new ID to its kind's list. IDs are stored with
//     each universe, so never rename or reuse one. Changing what an
//     existing ID patches needs upgrades: patches that take the earlier
//     patches back to stock, so Upgrade can move games made with them
//     on. Recordings hold the files they started from, so those games'
//     earlier sessions still replay.
//   - Make its changes from patches. bytesAt is the one kind so far: an
//     in-place change that checks the bytes it replaces. Another kind
//     (a text file, a data file) implements patch.
//   - Show it in a game test: a bug fix in TestBugsInGame, the bug on
//     stock and gone when fixed; a mode or backport in its own test.
package fixes

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/mrdon/twvault/internal/tw103d/logintax"
)

// Fix is one patch set: what it changes in the game, and the changes.
type Fix struct {
	ID    string // stable: kept with each universe
	Kind  Kind
	Name  string // short, as the sysop sees it
	About string // the bug or behaviour, and what the patch does
	// patches are applied in order; together they are the fix.
	patches []patch
	// upgrades undo patches earlier builds made for this fix: each
	// changes what such a patch wrote back to stock. Upgrade applies
	// them, then patches, to a game made with those builds.
	upgrades []patch
}

// Kind is what a patch set is to the sysop. Its value is a stable word,
// safe to store or put in a form.
type Kind string

const (
	BugFix   Kind = "fix"
	Mode     Kind = "mode"
	Backport Kind = "backport"
)

// Kinds are the kinds in the order the sysop sees them.
var Kinds = []Kind{BugFix, Mode, Backport}

// Title is the kind's heading where patch sets are listed.
func (k Kind) Title() string {
	switch k {
	case BugFix:
		return "Bug fixes"
	case Mode:
		return "Modes"
	case Backport:
		return "Backports"
	}
	return string(k)
}

// Of lists the patch sets of one kind, in catalogue order.
func Of(k Kind) []Fix {
	var out []Fix
	for _, f := range catalogue() {
		if f.Kind == k {
			out = append(out, f)
		}
	}
	return out
}

// KindOf is the kind of the patch set id, "" for an unknown ID.
func KindOf(id string) Kind {
	f, _ := Lookup(id)
	return f.Kind
}

// patch is one change to a game file.
type patch interface {
	// apply makes the change in fs, doing nothing if it is already made.
	// It fails with ErrNotStock if the file is neither as the patch
	// expects nor already patched.
	apply(fs *files) error
	// applied reports whether the change is in fs.
	applied(fs *files) (bool, error)
	// span is the file and byte range it changes, so tests can check
	// that no two patches touch the same bytes.
	span() (file string, from, to int)
}

// ErrNotStock means a file is neither as a patch expects nor already
// patched: another version, or another patch over the same bytes.
var ErrNotStock = logintax.ErrNotStock // one error for every patch, the tax's too

// IDs lists every fix's ID: what a new game gets by default.
func IDs() []string {
	ids := make([]string, len(All))
	for i, f := range All {
		ids[i] = f.ID
	}
	return ids
}

// Lookup finds a fix by ID.
func Lookup(id string) (Fix, bool) {
	for _, f := range catalogue() {
		if f.ID == id {
			return f, true
		}
	}
	return Fix{}, false
}

// catalogue is every patch set: the fixes, the modes, the backports.
func catalogue() []Fix { return slices.Concat(All, Modes, Backports) }

// Check reports an unknown ID.
func Check(ids []string) error {
	for _, id := range ids {
		if _, ok := Lookup(id); !ok {
			return fmt.Errorf("unknown bug fix %q", id)
		}
	}
	return nil
}

// Apply makes the fixes in the copies of the game files in gameDir. A
// fix already in place is left alone. Run it only while no game program
// runs, before the universe is first saved, so recordings (whose
// dir_sha256 covers every file) replay against the patched files. Every
// patch is checked before any file is written, so a refusal leaves the
// game as it was.
//
// Patches check only what they change, not the whole file, so fixes
// stack on the ship name patch (package ships). Run PatchNames first: it
// refuses anything but the stock programs.
func Apply(gameDir string, ids []string) error {
	if err := Check(ids); err != nil {
		return err
	}
	fs := &files{dir: gameDir}
	for _, id := range ids {
		f, _ := Lookup(id)
		for _, p := range f.patches {
			if err := p.apply(fs); err != nil {
				return fmt.Errorf("bug fix %s: %w", id, err)
			}
		}
	}
	return fs.write()
}

// Upgrade moves a game made with an earlier build's patches for its
// fixes (ids, as stored with the universe) to the current ones: a fix
// with an upgrade not yet in place gets its upgrades, then its patches.
// Fixes not in ids are never touched, and a game already up to date is
// not written; upgraded reports whether anything changed. Like Apply,
// run it only while no game program runs, and before the session that
// should see it is recorded (a recording holds the files it starts
// from). Every patch is checked before any file is written.
func Upgrade(gameDir string, ids []string) (upgraded bool, err error) {
	if err := Check(ids); err != nil {
		return false, err
	}
	fs := &files{dir: gameDir}
	for _, id := range ids {
		f, _ := Lookup(id)
		stale := false
		for _, u := range f.upgrades {
			done, err := u.applied(fs)
			if err != nil {
				return false, err
			}
			stale = stale || !done
		}
		if !stale {
			continue
		}
		for _, p := range append(f.upgrades[:len(f.upgrades):len(f.upgrades)], f.patches...) {
			if err := p.apply(fs); err != nil {
				return false, fmt.Errorf("bug fix %s: %w", id, err)
			}
		}
		upgraded = true
	}
	if !upgraded {
		return false, nil
	}
	return true, fs.write()
}

// Applied lists the fixes in place in gameDir.
func Applied(gameDir string) ([]string, error) {
	fs := &files{dir: gameDir}
	var out []string
	for _, f := range catalogue() {
		in := true
		for _, p := range f.patches {
			ok, err := p.applied(fs)
			if err != nil {
				return nil, err
			}
			in = in && ok
		}
		if in {
			out = append(out, f.ID)
		}
	}
	return out, nil
}

// files reads game files once and writes back the changed ones.
type files struct {
	dir   string
	data  map[string][]byte
	dirty map[string]bool
}

// get returns a file's bytes, to read or change in place; changed marks
// it to be written.
func (fs *files) get(name string, changed bool) ([]byte, error) {
	if fs.data == nil {
		fs.data, fs.dirty = map[string][]byte{}, map[string]bool{}
	}
	b, ok := fs.data[name]
	if !ok {
		var err error
		if b, err = os.ReadFile(filepath.Join(fs.dir, name)); err != nil {
			return nil, err
		}
		fs.data[name] = b
	}
	if changed {
		fs.dirty[name] = true
	}
	return b, nil
}

func (fs *files) write() error {
	var names []string
	for n := range fs.dirty {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		p := filepath.Join(fs.dir, n)
		st, err := os.Stat(p)
		if err != nil {
			return err
		}
		if err := os.WriteFile(p, fs.data[n], st.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}
