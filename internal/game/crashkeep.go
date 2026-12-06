package game

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/cpu"
	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/internal/replay"
)

// CrashDirEnv names a directory in which to keep what is needed to debug
// a DOS program that fails (exits non-zero, or the emulator stops it):
// unattended runs such as rival seasons hit rare failures that would
// otherwise leave nothing behind. With it set, every DOS run on a game
// (the game, setup, maintenance, add-ons) is recorded (docs/replay.md);
// a run that ends well throws its recording away, one that fails keeps
// it, so the failure replays exactly, with its local screen and the game
// directory as the run left it. Recording costs a snapshot of the game
// directory per run, so leave it unset for normal play.
const CrashDirEnv = "TWVAULT_CRASH_DIR"

// crashKeeper records one run for CrashDirEnv.
type crashKeeper struct {
	dir, path string
	w         *replay.Writer
	m         *dos.Machine
}

// keepCrashes starts recording a run of exe for CrashDirEnv, if it is set
// and the run isn't already being recorded or replayed. It returns nil
// when there is nothing to do.
func (s *Session) keepCrashes(exe, tail, path string, env []string, m *dos.Machine) *crashKeeper {
	dir := os.Getenv(CrashDirEnv)
	if dir == "" || m.Journaled() {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Warn("crash dir", "err", err)
		return nil
	}
	f, err := os.CreateTemp(dir, "run-*.twrec")
	if err != nil {
		log.Warn("crash dir", "err", err)
		return nil
	}
	f.Close()
	start := m.Now()
	name, off := start.Zone()
	start = start.In(time.FixedZone(name, off))
	h := replay.Header{
		Twvault: BuildVersion, Game: "tw2002", Version: s.Version.ID,
		Player: s.Caller.Name, Node: s.Caller.Node, Start: start,
		Exe: exe, Tail: tail, Path: path, Env: env,
	}
	w, err := replay.Create(f.Name(), h, s.GameDir)
	if err != nil {
		log.Warn("crash dir: recording", "err", err)
		os.Remove(f.Name())
		return nil
	}
	m.Record(w, start)
	return &crashKeeper{dir: dir, path: f.Name(), w: w, m: m}
}

// done closes the recording, and keeps it with the screen and the game
// directory if the run failed (code non-zero or err set).
func (k *crashKeeper) done(s *Session, exe string, code byte, err error) {
	if k == nil {
		return
	}
	if cerr := k.w.Close(); cerr != nil {
		log.Warn("crash dir: closing the recording", "err", cerr)
	}
	// A stop asked for (a sysop program's Until, a hang-up's grace) is
	// not a failure of the program.
	if code == 0 && (err == nil || errors.Is(err, dos.ErrStopped)) {
		os.Remove(k.path)
		return
	}
	why := fmt.Sprintf("code%d", code)
	if err != nil {
		why = "error"
	}
	out := filepath.Join(k.dir, fmt.Sprintf("%s-%s-%s", time.Now().Format("20060102-150405.000"),
		strings.TrimSuffix(strings.ToLower(exe), ".exe"), why))
	if merr := os.MkdirAll(out, 0o755); merr != nil {
		log.Warn("crash dir", "err", merr)
		return
	}
	var errs []error
	errs = append(errs, os.Rename(k.path, filepath.Join(out, "run.twrec")))
	c := k.m.CPU
	note := fmt.Sprintf("exe %s\ncode %d\nerr %v\ngame %s\ncaller %s\nstopped at %04X:%04X after %d instructions\n\n%s\n",
		exe, code, err, s.GameDir, s.Caller.Name, c.S[cpu.CS], c.IP, c.Cycles, strings.Join(k.m.Screen(), "\n"))
	errs = append(errs, os.WriteFile(filepath.Join(out, "screen.txt"), []byte(note), 0o644))
	if snap, _, serr := replay.Snapshot(s.GameDir); serr != nil {
		errs = append(errs, serr)
	} else {
		errs = append(errs, os.WriteFile(filepath.Join(out, "after.zip"), snap, 0o644))
	}
	if e := errors.Join(errs...); e != nil {
		log.Warn("crash dir: keeping the failed run", "err", e)
	}
	log.Warn("kept a failed run", "exe", exe, "code", code, "dir", out)
}
