package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/mrdon/twvault/internal/log"
)

// A Mod is a period sysop add-on for a game: a program a BBS sysop ran
// beside the game to change its universe, usually in the nightly event
// after the game's own maintenance (a roaming StarDock, random fighters,
// bank interest), sometimes after each player's session. A game's mods
// are chosen per game (they change its data files) and installed into
// its directory, the C: drive, as a sysop copied them into the game's
// directory.
type Mod struct {
	ID     string
	Name   string
	Author string
	Year   int
	// Desc says in a line what it does to the game.
	Desc string
	// URL is where the original distribution can be downloaded.
	URL string
	// Archives are the mod's distribution files: each is unpacked into a
	// scratch directory, and the files matching Files are copied from
	// there into the game directory.
	Archives []Archive
	Files    []string
	// Install runs once, in the game directory, after the files are
	// copied (e.g. an installer that writes the program).
	Install []Step
	// Daily runs in the nightly maintenance, after the game's own.
	Daily []ModStep
	// AfterSession runs each time a player's session ends.
	AfterSession []ModStep
	// Conflicts lists mods that can't be enabled with this one, e.g.
	// because both rewrite the same records.
	Conflicts []string
	// Destructive mods can wipe out players' ships, planets or
	// holdings faster than players can respond.
	Destructive bool
	// Games lists the IDs of the versions it works with (see WorksWith).
	Games []string
}

// ModStep is a mod program run with no player attached.
type ModStep struct {
	Step
	// Needs is a game file the program fails without, which the game
	// only creates once players use what it holds (e.g. GALABANK.DAT,
	// the bank's accounts): until it exists the step is skipped.
	Needs string
	// Host, if set, is one of twvault's own add-ons' steps, run in Go on the
	// game directory instead of a DOS program (Step is then unused).
	Host func(gameDir string) error
}

// modsFile lists the IDs of the mods enabled on a game, in the game dir.
const modsFile = ".tw-mods.json"

// LookupMod finds a mod by ID.
func LookupMod(id string) (Mod, error) {
	for _, m := range mods {
		if strings.EqualFold(m.ID, id) {
			return m, nil
		}
	}
	return Mod{}, fmt.Errorf("unknown mod %q", id)
}

// AllMods lists every mod.
func AllMods() []Mod { return mods }

// ModsFor lists the mods that work with v.
func ModsFor(v Version) []Mod {
	var out []Mod
	for _, m := range mods {
		if m.WorksWith(v) {
			out = append(out, m)
		}
	}
	return out
}

// WorksWith reports whether the mod supports version v (or the version v
// is a registered copy of).
func (m Mod) WorksWith(v Version) bool {
	for _, g := range m.Games {
		if g == v.ID || g == v.SeedID() {
			return true
		}
	}
	return false
}

// Builtin reports whether the mod is one of twvault's own, run in Go
// (ModStep.Host), rather than a period program with a download.
func (m Mod) Builtin() bool { return len(m.Archives) == 0 }

// Hooks names when the mod runs, e.g. "daily, after each session".
func (m Mod) Hooks() string {
	var h []string
	if len(m.Daily) > 0 {
		h = append(h, "daily")
	}
	if len(m.AfterSession) > 0 {
		h = append(h, "after each session")
	}
	return strings.Join(h, ", ")
}

// CheckMods looks up the mods ids names for v, checking each works with
// v and that none conflict.
func CheckMods(v Version, ids []string) ([]Mod, error) {
	var out []Mod
	seen := map[string]bool{}
	for _, id := range ids {
		m, err := LookupMod(id)
		if err != nil {
			return nil, err
		}
		if seen[m.ID] {
			continue
		}
		if !m.WorksWith(v) {
			return nil, fmt.Errorf("%s does not work with %s", m.Name, v.Title())
		}
		seen[m.ID] = true
		out = append(out, m)
	}
	for _, a := range out {
		for _, b := range out {
			if a.conflictsWith(b) {
				return nil, fmt.Errorf("%s and %s can't be used together", a.Name, b.Name)
			}
		}
	}
	return out, nil
}

func (m Mod) conflictsWith(o Mod) bool {
	for _, c := range m.Conflicts {
		if c == o.ID {
			return true
		}
	}
	for _, c := range o.Conflicts {
		if c == m.ID {
			return true
		}
	}
	return false
}

// EnabledMods lists the mods enabled on the game in gameDir.
func EnabledMods(gameDir string) ([]Mod, error) {
	b, err := os.ReadFile(filepath.Join(gameDir, modsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var ids []string
	if err := json.Unmarshal(b, &ids); err != nil {
		return nil, fmt.Errorf("%s: %w", modsFile, err)
	}
	var out []Mod
	for _, id := range ids {
		m, err := LookupMod(id)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

// SetMods makes ids the mods enabled on s's game, installing any that
// aren't installed yet; an empty list turns them all off. A mod turned
// off stops running, but its files stay. Call it holding the game's lock,
// after the version is installed. Mods first run at the next daily
// maintenance (or session end): a game's maintenance for today may have
// run already.
func (s *Session) SetMods(ids []string, status func(string)) error {
	ms, err := CheckMods(s.Version, ids)
	if err != nil {
		return err
	}
	for _, m := range ms {
		if !s.modInstalled(m) {
			if err := s.installMod(m, status); err != nil {
				return fmt.Errorf("install %s: %w", m.Name, err)
			}
		}
	}
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, m.ID)
	}
	b, _ := json.Marshal(out)
	return os.WriteFile(filepath.Join(s.GameDir, modsFile), append(b, '\n'), 0o644)
}

// modInstalled reports whether the programs the mod runs are in place.
func (s *Session) modInstalled(m Mod) bool {
	for _, st := range append(append([]ModStep(nil), m.Daily...), m.AfterSession...) {
		if st.Host != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(s.GameDir, st.Exe)); err != nil {
			return false
		}
	}
	return true
}

// installMod copies the mod's files into the game directory and runs its
// installer, as a sysop set one up.
func (s *Session) installMod(m Mod, status func(string)) error {
	if err := s.unpackMod(m, status); err != nil {
		return err
	}
	for _, st := range m.Install {
		status("Installing " + m.Name + "...")
		if err := s.local(st); err != nil {
			return err
		}
	}
	return nil
}

// unpackMod unpacks the mod's archives into a scratch directory in the
// game dir and copies its Files from there.
func (s *Session) unpackMod(m Mod, status func(string)) error {
	tmp, err := os.MkdirTemp(s.GameDir, ".tw-mod-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	d := Dirs{Data: tmp}
	v := Version{ID: "mod", Archives: m.Archives}
	if err := d.Install(v, status); err != nil {
		return err
	}
	return copyModFiles(d.GameDir(v), s.GameDir, m.Files)
}

// copyModFiles copies the files under src whose names match pats (DOS
// wildcards, any case) into dst, named in upper case as DOS kept them.
// Some archives keep their files in a directory: those are found too.
func copyModFiles(src, dst string, pats []string) error {
	var files []string
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			files = append(files, p)
		}
		return err
	})
	if err != nil {
		return err
	}
	for _, pat := range pats {
		found := false
		for _, f := range files {
			name := strings.ToUpper(filepath.Base(f))
			if ok, _ := path.Match(strings.ToUpper(pat), name); !ok {
				continue
			}
			found = true
			b, err := os.ReadFile(f)
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(dst, name), b, 0o644); err != nil {
				return err
			}
		}
		if !found {
			return fmt.Errorf("no file %s in the archive", pat)
		}
	}
	return nil
}

// modHook picks a mod's steps for one hook.
type modHook func(Mod) []ModStep

var (
	dailyHook   modHook = func(m Mod) []ModStep { return m.Daily }
	sessionHook modHook = func(m Mod) []ModStep { return m.AfterSession }
)

// runMods runs the enabled mods' steps for hook, in the order the mods
// were enabled. A mod that fails is logged and the rest still run: an
// add-on going wrong mustn't keep players out of the game. The errors
// are returned joined.
func (s *Session) runMods(hook modHook, status func(string)) error {
	if s.Version.Win32 {
		return nil
	}
	ms, err := EnabledMods(s.GameDir)
	if err != nil {
		return err
	}
	var errs []error
	for _, m := range ms {
		steps := hook(m)
		if len(steps) > 0 && status != nil {
			status("Running " + m.Name + "...")
		}
		for _, st := range steps {
			if st.Needs != "" {
				if _, err := os.Stat(filepath.Join(s.GameDir, st.Needs)); err != nil {
					log.Info("skipping mod step: game file not created yet", "mod", m.ID, "exe", st.Exe, "needs", st.Needs)
					continue
				}
			}
			run := func() error { return s.local(st.Step) }
			if st.Host != nil {
				run = func() error { return st.Host(s.GameDir) }
			}
			if err := run(); err != nil {
				log.Error("mod failed", "mod", m.ID, "exe", st.Exe, "err", err)
				errs = append(errs, fmt.Errorf("%s: %w", m.Name, err))
			}
		}
	}
	return errors.Join(errs...)
}
