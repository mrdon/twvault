package main

import (
	"bytes"
	"fmt"
	"os"
	"sync/atomic"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/game"
	"golang.org/x/term"
)

// playWithHelper runs the game with the player at the helper's PC: the
// terminal shows that PC's text screen (as for sysop tools) and the keys
// go to its keyboard.
func playWithHelper(s *game.Session, kbd *dos.Input, eventsPath string, eventsRaw bool) error {
	fd := int(os.Stdin.Fd())
	tty := term.IsTerminal(fd)
	out := &syncWriter{w: os.Stdout}
	s.Out = out
	if tty {
		if w, h, err := term.GetSize(int(os.Stdout.Fd())); err == nil && (w < 80 || h < 25) {
			return fmt.Errorf("the terminal is %dx%d; playing with a helper needs at least 80x25", w, h)
		}
		old, err := term.MakeRaw(fd)
		if err != nil {
			return err
		}
		defer term.Restore(fd, old)
	}
	if eventsPath != "" {
		f, err := os.Create(eventsPath)
		if err != nil {
			return err
		}
		defer f.Close()
		s.Events = events.New(f, events.Options{Raw: eventsRaw})
		defer s.Events.Close()
	}
	var machine atomic.Pointer[dos.Machine]
	s.HelperStarted = machine.Store
	go helperKeys(kbd, tty)
	err := s.Run()
	out.Write([]byte(dos.LocalScreenReset + "\x1b[2J\x1b[H"))
	return err
}

// helperKeys types stdin on the helper PC's keyboard. Ctrl-] hangs up:
// the keyboard closes, the line drops and both programs end.
func helperKeys(kbd *dos.Input, tty bool) {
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
				d.FlushTo(kbd)
				kbd.Close()
				return
			}
			if i := bytes.IndexByte(p, escapeKey); tty && i >= 0 {
				d.FeedTo(kbd, p[:i])
				d.FlushTo(kbd)
				kbd.Close()
				return
			}
			d.FeedTo(kbd, p)
			flush = nil
			if d.Pending() {
				flush = time.After(escTimeout)
			}
		case <-flush:
			d.FlushTo(kbd)
			flush = nil
		}
	}
}
