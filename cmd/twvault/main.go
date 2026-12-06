// Command twvault runs classic TradeWars and TradeWars-style DOS door games with
// no setup. Run it bare to pick a game from a menu, or name one:
//
//	twvault
//	twvault --mode 1.03d
//
// Sysop programs (game editors, maintenance) run separately with "twvault tool"
// (see tool.go).
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/user"
	"time"

	"golang.org/x/term"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/events"
	_ "github.com/mrdon/twvault/internal/events/decoders" // per-version event decoders
	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/log"
	tterm "github.com/mrdon/twvault/internal/term"
)

// Set by GoReleaser (and `make build`) via -ldflags -X.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "tool" {
		code, err := runTool(os.Args[2:])
		if err != nil {
			fmt.Fprintln(os.Stderr, "twvault:", err)
			code = max(code, 1)
		}
		os.Exit(code)
	}
	if len(os.Args) > 1 && os.Args[1] == "replay" {
		if err := runReplay(os.Args[2:]); err != nil && !errors.Is(err, errQuit) {
			fmt.Fprintln(os.Stderr, "twvault:", err)
			os.Exit(1)
		}
		return
	}
	if err := run(); errors.Is(err, errQuit) {
		return
	} else if err != nil {
		fmt.Fprintln(os.Stderr, "twvault:", err)
		os.Exit(1)
	}
}

func run() error {
	mode := flag.String("mode", "", "game version to play (omit to pick from a menu)")
	list := flag.Bool("list", false, "list available game versions and exit")
	raw := flag.Bool("raw", false, "pass raw CP437/ANSI bytes through (for ssh/inetd use)")
	player := flag.String("user", defaultUser(), "player name (defaults to $USER)")
	logPath := flag.String("log", os.Getenv("TW_LOG"), "write a debug log to this file")
	trace := flag.Bool("trace", false, "log every DOS/BIOS call (with --log)")
	eventsPath := flag.String("events", os.Getenv("TW_EVENTS"), "write the game's event stream (JSON lines, see docs/events.md) to this file")
	eventsIn := flag.String("events-in", os.Getenv("TW_EVENTS_IN"), "read commands for the game (JSON lines, see docs/events.md) appended to this file or FIFO; needs --events")
	record := flag.String("record", "", "record the game session into this file, to replay it exactly (see docs/replay.md)")
	eventsRaw := flag.Bool("events-raw", os.Getenv("TW_EVENTS_RAW") != "", "include the game's file I/O in the event stream (reveals hidden game data)")
	showVersion := flag.Bool("version", false, "print version and exit")
	helperID := flag.String("helper", "", "play through a period DOS helper program, e.g. twhelp90 (see --list)")
	modIDs := flag.String("mods", "", `sysop add-ons to run on this game from now on, comma-separated, e.g. roamsd,twbank ("none" turns them off; see --list)`)
	flag.Parse()
	if *showVersion {
		fmt.Printf("twvault %s (%s, %s)\n", version, commit, date)
		return nil
	}

	if err := log.Init(*logPath, slog.LevelDebug); err != nil {
		return err
	}
	if *list {
		for _, v := range game.All() {
			fmt.Printf("%-14s %-44s %4d  %s\n", v.ID, v.Title(), v.Year, v.Author)
		}
		fmt.Println("\nHelpers (--helper):")
		for _, h := range game.AllHelpers() {
			fmt.Printf("%-14s %-44s %4d  %s\n", h.ID, h.Name, h.Year, h.Author)
		}
		listMods()
		return nil
	}
	dirs, err := game.DefaultDirs()
	if err != nil {
		return err
	}
	var v game.Version
	switch {
	case *mode != "":
		v, err = game.Lookup(*mode)
	case term.IsTerminal(int(os.Stdin.Fd())):
		v, err = pick(dirs.Data, dirs)
	default:
		err = errors.New("no --mode given and stdin is not a terminal (see --list)")
	}
	if err != nil {
		return err
	}
	var helper *game.Helper
	if *helperID != "" {
		h, err := game.LookupHelper(*helperID)
		if err != nil {
			return err
		}
		if !h.WorksWith(v) {
			return fmt.Errorf("%s does not work with %s", h.Name, v.Title())
		}
		helper = &h
	}
	if *eventsIn != "" && *eventsPath == "" {
		return errors.New("--events-in needs --events: replies and errors are written there")
	}
	// Lock before unpacking, so two players starting a new version at
	// once don't both unpack it.
	if err := os.MkdirAll(dirs.GameDir(v), 0o755); err != nil {
		return err
	}
	in := dos.NewInput()
	s := &game.Session{
		Version:   v,
		GameDir:   dirs.GameDir(v),
		Caller:    game.Caller{Name: *player}, // Lock picks the node
		In:        in,
		TraceInts: *trace,
		Record:    *record,
	}
	game.BuildVersion = version
	release, err := s.Lock()
	if err != nil {
		return err
	}
	defer release()
	if !dirs.Installed(v) {
		status := func(s string) { fmt.Fprintln(os.Stderr, s) }
		if err := dirs.Install(v, status); err != nil {
			return err
		}
	}
	if err := setMods(s, *modIDs); err != nil {
		return err
	}
	if helper != nil {
		status := func(s string) { fmt.Fprintln(os.Stderr, s) }
		if err := dirs.InstallHelper(*helper, status, nil); err != nil {
			return err
		}
		s.Helper, s.HelperDir = helper, dirs.HelperDir(*helper)
	}
	// Setup and maintenance show their own screen on a terminal, and a
	// status line otherwise.
	status := func(msg string) { fmt.Fprintln(os.Stderr, msg) }
	scr := newSetupScreen(*raw)
	if scr != nil {
		s.Screen = scr
		status = func(string) {}
	}
	err = s.Prepare(status)
	scr.done()
	s.Screen = nil
	if err != nil {
		return err
	}

	// The event stream, with or without a helper.
	if *eventsPath != "" {
		f, err := os.Create(*eventsPath)
		if err != nil {
			return err
		}
		defer f.Close()
		s.Events = events.New(f, events.Options{Raw: *eventsRaw})
		defer s.Events.Close()
		if *eventsIn != "" {
			if err := s.Events.Follow(*eventsIn); err != nil {
				return err
			}
		}
	}
	// Ctrl-] hangs up: the carrier drops, and a game that doesn't save
	// and exit within the grace period is stopped.
	ctx, hangUp := context.WithCancel(context.Background())
	defer hangUp()
	lim := game.Limits{Grace: hangupGrace}
	if helper != nil {
		return playWithHelper(ctx, hangUp, s, in, lim)
	}
	out := io.Writer(os.Stdout)
	tty := term.IsTerminal(int(os.Stdin.Fd()))
	if tty && !*raw {
		old, err := term.MakeRaw(int(os.Stdin.Fd()))
		if err != nil {
			return err
		}
		defer func() {
			os.Stdout.WriteString("\x1b[0m")
			term.Restore(int(os.Stdin.Fd()), old)
		}()
		out = &filterWriter{f: tterm.NewFilter(), w: os.Stdout}
		fmt.Fprint(os.Stderr, "Press Ctrl-] to hang up.\r\n")
	}
	go readKeys(in, tty, func() {
		os.Stdout.WriteString("\x1b[0m\r\n[hanging up]\r\n")
		hangUp()
	})

	s.Out = out
	err = game.Run(ctx, s, lim)
	os.Stdout.WriteString("\x1b[0m\r\n")
	return err
}

func defaultUser() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return u.Username
	}
	return "Player"
}

// readKeys feeds stdin to the game. Terminal Delete becomes DOS backspace,
// and piped newlines become carriage returns.
//
// On a terminal, Ctrl-] calls hangUp, and reading stops. The end of
// stdin closes the input: carrier drops, and the game saves and exits as
// if a BBS caller had disconnected.
func readKeys(in *dos.Input, tty bool, hangUp func()) {
	buf := make([]byte, 256)
	for {
		n, err := os.Stdin.Read(buf)
		if n > 0 {
			p := buf[:n]
			if i := bytes.IndexByte(p, escapeKey); tty && i >= 0 {
				in.Write(p[:i])
				hangUp()
				return
			}
			p = bytes.ReplaceAll(p, []byte{0x7f}, []byte{0x08})
			if !tty {
				p = bytes.ReplaceAll(p, []byte("\r\n"), []byte("\r"))
				p = bytes.ReplaceAll(p, []byte("\n"), []byte("\r"))
			}
			in.Write(p)
		}
		if err != nil {
			in.Close()
			return
		}
	}
}

const (
	escapeKey   = 0x1d // Ctrl-]
	hangupGrace = game.DefaultHangupGrace
)

// exitAfterHangUp drops carrier and, if the program hasn't exited after
// hangupGrace, ends the process: for a replay's fork, which isn't a
// game.Session run (game.Run stops a live game itself).
func exitAfterHangUp(in *dos.Input, restore func()) {
	os.Stdout.WriteString("\x1b[0m\r\n[hanging up]\r\n")
	in.Close()
	time.AfterFunc(hangupGrace, func() {
		restore()
		fmt.Fprintln(os.Stderr, "twvault: game did not exit after hang-up; stopping")
		os.Exit(1)
	})
}

type filterWriter struct {
	f *tterm.Filter
	w io.Writer
}

func (fw *filterWriter) Write(p []byte) (int, error) {
	if _, err := fw.w.Write(fw.f.Write(p)); err != nil {
		return 0, err
	}
	return len(p), nil
}
