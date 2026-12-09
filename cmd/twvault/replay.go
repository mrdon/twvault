package main

// "twvault replay" runs a session recorded with --record again, exactly
// (docs/replay.md):
//
//	twvault replay game.twrec                   show it, as fast as it runs
//	twvault replay --speed 1 game.twrec         at the pace it was played
//	twvault replay --events ev.jsonl game.twrec write its event stream
//	twvault replay --to-turn 40 --fork game.twrec  play on from turn 40
//	twvault replay --gif clip.gif --from 1m --to 1m20s game.twrec  a clip
//	twvault replay --gif clip.gif --filters baud=2400,crt game.twrec  restyled

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"

	"golang.org/x/term"

	"github.com/mrdon/twvault/internal/clip"
	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/internal/replay"
	tterm "github.com/mrdon/twvault/internal/term"
)

const replayUsage = `usage: twvault replay [flags] <recording>

Runs a session recorded with "twvault --record" again, from a copy of the
game as it was when the session started. The player's own game is not
touched.

flags:
`

func runReplay(args []string) error {
	fs := flag.NewFlagSet("replay", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), replayUsage)
		fs.PrintDefaults()
	}
	eventsPath := fs.String("events", "", "write the replayed session's event stream (docs/events.md) to this file")
	eventsRaw := fs.Bool("events-raw", false, "include file I/O in the event stream")
	toTurn := fs.Int64("to-turn", 0, "stop after this turn of the event stream (its seq)")
	speed := fs.Float64("speed", 0, "pace: 1 replays at the recorded speed, 2 twice as fast; 0 as fast as it runs")
	fork := fs.Bool("fork", false, "play on from where the replay stops: play from here, in a copy of the game")
	dir := fs.String("dir", "", "restore the game into this empty directory and keep it (default: a temporary one)")
	quiet := fs.Bool("quiet", false, "don't show the game's output")
	gifPath := fs.String("gif", "", "render the session (or --from to --to) as an animated GIF in this file")
	from := fs.Duration("from", 0, "with --gif: where the clip starts, as time into the session (e.g. 1m30s)")
	to := fs.Duration("to", 0, "with --gif: where the clip ends (default: the end)")
	filters := fs.String("filters", "", "with --gif: restyle the clip, e.g. cut_dead_time,baud=2400,timelapse=2,phosphor=amber,crt")
	logPath := fs.String("log", os.Getenv("TW_LOG"), "write a debug log to this file")
	var rest []string
	for {
		if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
			return nil
		} else if err != nil {
			return err
		}
		if fs.NArg() == 0 {
			break
		}
		rest = append(rest, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if len(rest) != 1 {
		fs.Usage()
		return errors.New("replay: name one recording")
	}
	if *toTurn > 0 && *eventsPath == "" {
		return errors.New("replay: --to-turn counts the event stream's turns; give --events too")
	}
	if *gifPath == "" && (*from != 0 || *to != 0 || *filters != "") {
		return errors.New("replay: --from, --to and --filters are for a clip; give --gif too")
	}
	clipFilters, err := clip.ParseFilters(*filters)
	if err != nil {
		return err
	}
	if *gifPath != "" && *fork {
		return errors.New("replay: --gif and --fork don't mix")
	}
	if err := log.Init(*logPath, slog.LevelDebug); err != nil {
		return err
	}
	r, err := replay.Open(rest[0])
	if err != nil {
		return err
	}
	defer r.Close()

	gameDir, keep := *dir, *dir != "" || *fork
	if gameDir == "" {
		if gameDir, err = os.MkdirTemp("", "twvault-replay-"); err != nil {
			return err
		}
	} else if err := emptyDir(gameDir); err != nil {
		return err
	}
	if !keep {
		defer os.RemoveAll(gameDir)
	}

	out := io.Writer(io.Discard)
	tty := term.IsTerminal(int(os.Stdin.Fd()))
	restore := func() {}
	if !*quiet {
		out = os.Stdout
		if term.IsTerminal(int(os.Stdout.Fd())) {
			out = &filterWriter{f: tterm.NewFilter(), w: os.Stdout}
		}
	}
	in := dos.NewInput()
	if *fork {
		if tty {
			old, err := term.MakeRaw(int(os.Stdin.Fd()))
			if err != nil {
				return err
			}
			restore = func() {
				os.Stdout.WriteString("\x1b[0m")
				term.Restore(int(os.Stdin.Fd()), old)
			}
			defer restore()
		}
		go readKeys(in, tty, func() { exitAfterHangUp(in, restore) })
	}
	s := &game.Session{GameDir: gameDir, Out: out, In: in}
	if *eventsPath != "" {
		f, err := os.Create(*eventsPath)
		if err != nil {
			return err
		}
		defer f.Close()
		s.Events = events.New(f, events.Options{Raw: *eventsRaw})
		defer s.Events.Close()
	}
	h := r.Header()
	fmt.Fprintf(os.Stderr, "replaying %s %s, %s on node %d, from %s\r\n",
		h.Game, h.Version, h.Player, h.Node, h.Start.Format("2006-01-02 15:04:05"))
	live := false
	opt := game.ReplayOptions{Speed: *speed, ToTurn: *toTurn, Fork: *fork, Live: func() { live = true }}
	var c *clip.Clip
	if *gifPath != "" {
		c = clip.New(clip.Options{From: *from, To: *to, Filters: clipFilters})
		opt.Output = c.Write
	}
	err = game.Replay(s, r, opt)
	if c != nil && (err == nil || errors.Is(err, game.ErrReplayEnd)) {
		if gerr := writeClip(*gifPath, c); gerr != nil {
			return gerr
		}
	}
	restore()
	os.Stdout.WriteString("\x1b[0m\r\n")
	if keep {
		fmt.Fprintf(os.Stderr, "the game is in %s\n", gameDir)
	}
	switch {
	case errors.Is(err, game.ErrReplayEnd):
		fmt.Fprintln(os.Stderr, "replay stopped before the game exited")
		return nil
	case err == nil && live:
		fmt.Fprintln(os.Stderr, "the forked game exited")
	case err == nil:
		fmt.Fprintln(os.Stderr, "replay finished: the game exited where it did when recorded")
	}
	return err
}

// emptyDir makes sure dir exists and has nothing in it.
func emptyDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(ents) > 0 {
		return fmt.Errorf("replay: %s is not empty", dir)
	}
	return nil
}

// writeClip encodes a replay's clip into path.
func writeClip(path string, c *clip.Clip) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := c.Encode(f); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	fi, _ := os.Stat(path)
	fmt.Fprintf(os.Stderr, "wrote %s: %d frames, %d bytes\n", path, c.Frames(), fi.Size())
	return nil
}
