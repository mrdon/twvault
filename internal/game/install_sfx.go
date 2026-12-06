package game

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/log"
)

// runSFX runs an archive's DOS self-extracting programs inside the
// emulator, in the archive's directory, and removes each one afterwards.
func runSFX(gameDir string, a Archive, status func(string)) error {
	for _, entry := range a.SFX {
		exe, tail, _ := strings.Cut(entry, " ")
		if tail != "" {
			tail = " " + tail
		}
		status("Unpacking " + exe)
		dosDir := `C:\` + strings.ReplaceAll(a.Dir, "/", `\`)
		// A machine as every program on the game gets (no version yet:
		// plain 8086, no SHARE).
		s := &Session{GameDir: gameDir, Out: io.Discard, In: dos.NewInput()}
		m := s.newMachine()
		if a.Dir != "" && !m.FS.Chdir(dosDir) {
			return fmt.Errorf("unpack %s: no directory %s", exe, dosDir)
		}
		dosExe := strings.TrimSuffix(dosDir, `\`) + `\` + exe
		if err := m.Load(dosExe, tail, dosEnv(`C:\`)); err != nil {
			return fmt.Errorf("unpack %s: %w", exe, err)
		}
		log.Info("running self-extractor", "exe", dosExe, "tail", tail)
		code, err := runToExit(m)
		if err != nil {
			return fmt.Errorf("unpack %s: %w", exe, err)
		}
		if code != 0 {
			return fmt.Errorf("unpack %s: exited with code %d", exe, code)
		}
		if err := os.Remove(m.FS.Resolve(dosExe)); err != nil {
			return err
		}
	}
	return nil
}

// copyUp copies the archive files matching its Copy patterns from its
// directory to the game root.
func copyUp(gameDir string, a Archive) error {
	if len(a.Copy) == 0 {
		return nil
	}
	src := filepath.Join(gameDir, a.Dir)
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() || !matchAny(a.Copy, strings.ToUpper(e.Name())) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(gameDir, e.Name()), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func matchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if ok, _ := filepath.Match(strings.ToUpper(p), name); ok {
			return true
		}
	}
	return false
}
