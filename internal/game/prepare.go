package game

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/log"
)

const lastMaintFile = ".tw-maintenance"

// Prepare makes the game ready to play: it runs the version's first-use
// setup (e.g. creating the universe) and its daily maintenance once per
// calendar day, as a BBS sysop would. status receives progress messages.
// With s.Screen set, the programs' local screen is shown there as they run.
//
// A player joining others on a multi-node game (see Lock) runs neither:
// the first player in has set the game up, and maintenance waits for a
// session that finds nobody else on.
func (s *Session) Prepare(status func(string)) error {
	v := s.Version
	if s.othersOn() {
		if v.HasSetup() && !s.SetUp() {
			return errors.New("this game is not set up yet; try again when the other players have left")
		}
		if len(v.Daily) > 0 && !MaintainedToday(s.GameDir) {
			log.Info("skipping daily maintenance: other players are on", "version", v.ID)
		}
		return nil
	}
	if v.HasSetup() && !s.SetUp() {
		status("Setting up a new game (first run only)...")
		if err := s.runSetup(); err != nil {
			return err
		}
	}
	if len(v.Daily) == 0 || MaintainedToday(s.GameDir) {
		return nil
	}
	_, err := s.maintain(status)
	return err
}

// maintain runs one day's maintenance, for the day s.now() is in, and
// records it as done. It reports false if the version said the game
// wasn't ready for it (DailyWhen).
func (s *Session) maintain(status func(string)) (bool, error) {
	v := s.Version
	if v.DailyWhen != nil && !v.DailyWhen(s.GameDir) {
		log.Info("skipping daily maintenance: not ready", "version", v.ID)
		return false, nil
	}
	status("Running daily maintenance...")
	for _, st := range v.Daily {
		if err := s.local(st); err != nil {
			return false, err
		}
	}
	// The sysop's add-ons ran after the game's own maintenance in the
	// nightly event; one failing doesn't stop the night (runMods logs it).
	s.runMods(dailyHook, status)
	return true, writeMaintained(s.GameDir, s.now())
}

// HasSetup reports whether the version has a first-use setup.
func (v Version) HasSetup() bool { return len(v.Setup) > 0 && v.SetupCheck != "" }

// SetUp reports whether the version's first-use setup has been done.
func (s *Session) SetUp() bool {
	_, err := os.Stat(filepath.Join(s.GameDir, filepath.FromSlash(s.Version.SetupCheck)))
	return !os.IsNotExist(err)
}

// runSetup runs the first-use setup. A setup that fails or is stopped
// part way leaves no SetupCheck file, so it runs again next time.
func (s *Session) runSetup() error {
	for _, st := range s.Version.Setup {
		if err := s.local(st); err != nil {
			os.Remove(filepath.Join(s.GameDir, filepath.FromSlash(s.Version.SetupCheck)))
			return err
		}
	}
	if s.Version.SetupIsDaily {
		return markMaintained(s.GameDir)
	}
	// A new game gets its maintenance before the first play.
	os.Remove(filepath.Join(s.GameDir, lastMaintFile))
	return nil
}

// MaintainedToday reports whether the daily maintenance has run today,
// on the game's calendar.
func MaintainedToday(gameDir string) bool {
	b, _ := os.ReadFile(filepath.Join(gameDir, lastMaintFile))
	return strings.TrimSpace(string(b)) == GameNow(gameDir).Format("2006-01-02")
}

// markMaintained records today's maintenance (on the game's calendar)
// as done.
func markMaintained(gameDir string) error { return writeMaintained(gameDir, GameNow(gameDir)) }

// lastMaintained is the day the maintenance last ran, on the game's
// calendar; ok is false if it never has.
func lastMaintained(gameDir string) (day time.Time, ok bool) {
	b, err := os.ReadFile(filepath.Join(gameDir, lastMaintFile))
	if err != nil {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(string(b)), time.Local)
	return t, err == nil
}

// writeMaintained records the maintenance as last run on day t.
func writeMaintained(gameDir string, t time.Time) error {
	return os.WriteFile(filepath.Join(gameDir, lastMaintFile), []byte(t.Format("2006-01-02")+"\n"), 0o644)
}

// unattendedInputTimeout is how long a sysop program run by Prepare may
// wait for a keystroke nobody will type before it is stopped.
const unattendedInputTimeout = time.Minute

// unattendedMaxInstructions ends a sysop program run with no player
// that is stuck in a loop (dos.ErrTooLong), so a hung maintenance run
// can't hold a CI job or a server call for ever. The longest measured
// across the game tests (December 2026) was 1.03d's ROMULAN at 1.4
// billion, BIGBANG at 0.94 billion: this leaves over ten times that.
const unattendedMaxInstructions = 20_000_000_000

// clearOfHourEnd is t, or the next hour's start if t is in an hour's
// last minute. TW Events 0.45 times its ten-second pause by the minute
// and second alone, so a pause begun in an hour's last ten seconds never
// ends (it hung a twmp game's maintenance in December 2026); a sysop
// program starting at :59 would run into it.
func clearOfHourEnd(t time.Time) time.Time {
	if t.Minute() < 59 {
		return t
	}
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour()+1, 0, 0, 0, t.Location())
}

// dirNames is the set of names in dir.
func dirNames(dir string) map[string]bool {
	es, _ := os.ReadDir(dir)
	names := make(map[string]bool, len(es))
	for _, e := range es {
		names[e.Name()] = true
	}
	return names
}

// local runs a sysop program with no player attached, then its After.
func (s *Session) local(st Step) error {
	had := dirNames(s.GameDir)
	err := s.runLocal(st)
	for try := 0; try < st.Retries && errors.Is(err, dos.ErrTooLong); try++ {
		// What the stuck run began (UU's half-written GALAXY.UU) makes
		// the next refuse to start.
		for name := range dirNames(s.GameDir) {
			if !had[name] {
				os.Remove(filepath.Join(s.GameDir, name))
			}
		}
		log.Info("sysop program stuck: running it again", "exe", st.Exe, "try", try+2)
		err = s.runLocal(st)
	}
	if err != nil {
		return err
	}
	if st.After != nil {
		return st.After(s.GameDir)
	}
	return nil
}

func (s *Session) runLocal(st Step) error {
	if s.Version.Win32 {
		return s.localWin32(st)
	}
	log.Info("running sysop program", "exe", st.Exe, "tail", st.Tail)
	saved := *s
	defer func() { *s = saved }()
	in := dos.NewInput()
	if !st.WhenIdle {
		in.Write([]byte(st.Keys))
	}
	s.Out, s.In = io.Discard, in
	tail := st.Tail
	if strings.Contains(tail, "{drop}") {
		// Utilities that want a drop file get one for the sysop.
		c := Caller{Name: sysopName, Node: 1, Minutes: 120, Baud: s.Version.Baud, Now: s.now()}
		name, err := writeDropFile(s.Version.DropFile, s.GameDir, c)
		if err != nil {
			return err
		}
		tail = strings.ReplaceAll(tail, "{drop}", `C:\`+name)
	}
	var mach *dos.Machine
	err := s.execHook(st.Exe, tail, `C:\`, false, func(m *dos.Machine) {
		mach = m
		m.SetClock(clearOfHourEnd(m.Now()))
		m.MaxInstructions = unattendedMaxInstructions
		if st.MaxInstructions > 0 {
			m.MaxInstructions = st.MaxInstructions
		}
		if s.Screen != nil {
			m.AttachLocalScreen(s.Screen)
		}
		if s.Started != nil {
			s.Started(m)
		}
		m.SetBatch(st.Batch)
		m.NoMouse = true // nobody to move it; and the answers expect none
		// Nobody is at the keyboard: a program still asking once its
		// scripted answers have run out would otherwise wait forever.
		m.InputTimeout = unattendedInputTimeout
		if st.WhenIdle {
			m.TypeWhenIdle(st.Keys)
		}
		for _, a := range st.Answers {
			keys := a.Keys
			m.OnScreen(a.Prompt, func() {
				log.Info("answering setup prompt", "exe", st.Exe, "prompt", a.Prompt)
				in.Write([]byte(keys))
			})
		}
		for _, w := range st.Waits {
			d := w.For
			m.OnScreen(w.Prompt, func() { m.Advance(d) })
		}
		if st.Until != "" { // after the answers: watches fire in order
			m.OnScreen(st.Until, func() {
				log.Info("sysop program done", "exe", st.Exe, "screen", st.Until)
				m.Stop()
			})
		}
	})
	if st.Until != "" && errors.Is(err, dos.ErrStopped) {
		return nil
	}
	if errors.Is(err, dos.ErrTooLong) {
		return fmt.Errorf("%s: %w (stuck in a loop?)", st.Exe, err)
	}
	if errors.Is(err, dos.ErrInputTimeout) {
		if mach != nil { // where it was waiting, to fix the answers
			log.Info("unattended program stuck", "exe", st.Exe, "screen", strings.Join(mach.Screen(), "\n"))
		}
		return fmt.Errorf("%s: %w (its scripted answers did not fit)", st.Exe, err)
	}
	var exit *ExitError
	if st.AnyExit && errors.As(err, &exit) {
		log.Info("ignoring sysop program exit code", "exe", st.Exe, "code", exit.Code)
		return nil
	}
	return err
}
