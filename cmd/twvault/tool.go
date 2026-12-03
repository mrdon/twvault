package main

// "twvault tool" runs a version's sysop programs (editor, maintenance, new
// universe) at the emulated PC's own screen and keyboard, outside of play:
//
//	twvault tool --list --mode 1.03d
//	twvault tool edit --mode 1.03d
//	twvault tool reset --mode 1.03d --yes
//	twvault tool nextday --mode 1.03d

import (
	"bufio"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/term"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/log"
)

const toolUsage = `usage: twvault tool [flags] <tool>
       twvault tool --list --mode <version>

Runs a sysop program for a game version on its local screen and keyboard.
Tools can't run while someone is playing that game, and the game can't
be played while a tool runs. Press Ctrl-] to abort a tool.

flags:
`

// runTool is the "twvault tool" subcommand. It returns the tool's exit code.
func runTool(args []string) (int, error) {
	fs := flag.NewFlagSet("tool", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), toolUsage)
		fs.PrintDefaults()
	}
	mode := fs.String("mode", "", "game version (see twvault --list)")
	list := fs.Bool("list", false, "list the version's tools and exit")
	yes := fs.Bool("yes", false, "don't ask before running a destructive tool")
	player := fs.String("user", defaultUser(), "sysop name, shown to players who try to play meanwhile")
	logPath := fs.String("log", os.Getenv("TW_LOG"), "write a debug log to this file")
	trace := fs.Bool("trace", false, "log every DOS/BIOS call (with --log)")
	// Flags may come before or after the tool name.
	var rest []string
	for {
		if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
			return 0, nil
		} else if err != nil {
			return 2, err
		}
		if fs.NArg() == 0 {
			break
		}
		rest = append(rest, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if err := log.Init(*logPath, slog.LevelDebug); err != nil {
		return 1, err
	}
	if *mode == "" {
		return 2, errors.New("tool: --mode is required (see twvault --list)")
	}
	v, err := game.Lookup(*mode)
	if err != nil {
		return 1, err
	}
	if *list {
		listTools(v)
		return 0, nil
	}
	if len(rest) != 1 {
		fs.Usage()
		return 2, errors.New("tool: name one tool (see twvault tool --list --mode " + v.ID + ")")
	}
	if strings.EqualFold(rest[0], nextDayKey) {
		return nextDay(v, *player)
	}
	t, err := v.Tool(rest[0])
	if err != nil {
		return 1, err
	}
	return toolSession(v, t, *player, *yes, *trace)
}

func listTools(v game.Version) {
	if len(v.Tools) == 0 && !v.CanNextDay() {
		fmt.Printf("%s has no sysop tools\n", v.Title())
		return
	}
	if v.CanNextDay() {
		fmt.Printf("%-8s %s\n", nextDayKey, "Move the game on a day and run its maintenance (fresh turns)")
	}
	for _, t := range v.Tools {
		note := ""
		switch {
		case t.Destructive:
			note = "  (destroys the current game)"
		case t.Interactive:
			note = "  (interactive)"
		}
		fmt.Printf("%-8s %s%s\n", t.Key, t.Name, note)
	}
}

func toolSession(v game.Version, t game.Tool, player string, yes, trace bool) (int, error) {
	dirs, err := game.DefaultDirs()
	if err != nil {
		return 1, err
	}
	status := func(s string) { fmt.Fprintln(os.Stderr, s) }
	if !dirs.Installed(v) {
		if err := dirs.Install(v, status); err != nil {
			return 1, err
		}
	}
	in := dos.NewInput()
	s := &game.Session{
		Version:   v,
		GameDir:   dirs.GameDir(v),
		Caller:    game.Caller{Name: player, Node: 1},
		In:        in,
		TraceInts: trace,
	}
	release, err := s.LockTool(t)
	if err != nil {
		return 1, err
	}
	defer release()

	fd := int(os.Stdin.Fd())
	tty := term.IsTerminal(fd)
	if t.Destructive && !yes {
		if err := confirmDestructive(t, tty); err != nil {
			return 1, err
		}
	}
	if err := s.SetupForTool(t, status); err != nil {
		return 1, err
	}
	out := &syncWriter{w: os.Stdout}
	s.Out = out
	if tty {
		if w, h, err := term.GetSize(int(os.Stdout.Fd())); err == nil && (w < 80 || h < 25) {
			return 1, fmt.Errorf("the terminal is %dx%d; sysop tools need at least 80x25", w, h)
		}
		old, err := term.MakeRaw(fd)
		if err != nil {
			return 1, err
		}
		defer term.Restore(fd, old)
	}
	var machine atomic.Pointer[dos.Machine]
	go toolKeys(in, out, t, tty, &machine)
	code, err := s.RunTool(t, machine.Store)

	// Leave the tool's last screen up unless it was a full-screen program.
	end := dos.LocalScreenReset + "\x1b[25;1H\r\n"
	if t.Interactive {
		end = dos.LocalScreenReset + "\x1b[2J\x1b[H"
	}
	out.Write([]byte(end))
	switch {
	case errors.Is(err, dos.ErrStopped):
		return 1, fmt.Errorf("%s aborted", t.Exe)
	case err != nil:
		return 1, err
	case code != 0:
		fmt.Fprintf(os.Stderr, "%s exited with code %d\r\n", t.Exe, code)
	}
	return code, nil
}

// confirmDestructive makes the sysop type the tool's name in capitals.
func confirmDestructive(t game.Tool, tty bool) error {
	if !tty {
		return fmt.Errorf("%s destroys the current game; pass --yes to run it without a terminal", t.Key)
	}
	word := strings.ToUpper(t.Key)
	fmt.Fprintf(os.Stderr, "%s (%s) destroys the current game: every player, planet and port is lost.\n", t.Key, t.Name)
	fmt.Fprintf(os.Stderr, "Type %s to continue: ", word)
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	if strings.TrimSpace(line) != word {
		return errors.New("cancelled")
	}
	return nil
}

// syncWriter serialises writes to the terminal, so a prompt can hold it
// while the tool's screen updates wait.
type syncWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (sw *syncWriter) Write(p []byte) (int, error) {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	return sw.w.Write(p)
}

// escTimeout is how long a lone ESC waits for the rest of a sequence
// before it counts as the Esc key.
const escTimeout = 30 * time.Millisecond

// toolKeys turns terminal input into PC keystrokes for the tool. On a
// terminal, Ctrl-] offers to abort it.
func toolKeys(in *dos.Input, out *syncWriter, t game.Tool, tty bool, machine *atomic.Pointer[dos.Machine]) {
	chunks := make(chan []byte)
	go func() {
		defer close(chunks)
		for {
			buf := make([]byte, 256)
			n, err := os.Stdin.Read(buf)
			if n > 0 {
				chunks <- buf[:n]
			}
			if err != nil {
				return
			}
		}
	}()
	var d dos.KeyDecoder
	var flush <-chan time.Time
	for {
		select {
		case p, ok := <-chunks:
			if !ok {
				d.FlushTo(in)
				return
			}
			if i := bytes.IndexByte(p, escapeKey); tty && i >= 0 {
				d.FeedTo(in, p[:i])
				d.FlushTo(in)
				if confirmAbort(chunks, out, t, machine.Load()) {
					return
				}
				continue
			}
			d.FeedTo(in, p)
			flush = nil
			if d.Pending() {
				flush = time.After(escTimeout)
			}
		case <-flush:
			d.FlushTo(in)
			flush = nil
		}
	}
}

// confirmAbort asks whether to stop the tool. Screen updates wait while
// it asks; the tool's screen is redrawn if the answer is no.
func confirmAbort(chunks <-chan []byte, out *syncWriter, t game.Tool, m *dos.Machine) bool {
	if m == nil {
		return false
	}
	out.mu.Lock()
	defer out.mu.Unlock()
	fmt.Fprintf(out.w, "\x1b[0m\x1b[2J\x1b[H\x1b[?25h"+
		"Abort %s?\r\n\r\n"+
		"Stopping a program in the middle of writing its data files can leave\r\n"+
		"the game corrupted. Prefer the program's own exit if you can.\r\n\r\n"+
		"Abort now? (y/N) ", t.Exe)
	p, ok := <-chunks
	if ok && len(p) > 0 && (p[0] == 'y' || p[0] == 'Y') {
		fmt.Fprint(out.w, "y\r\n")
		m.Stop()
		return true
	}
	m.Repaint()
	return false
}
