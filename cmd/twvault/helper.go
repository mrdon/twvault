package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/game"
	"golang.org/x/term"
)

// playWithHelper runs the game with the player at the helper's PC: the
// terminal shows that PC's text screen (as for sysop tools) and the keys
// go to its keyboard. Ctrl-] calls hangUp.
func playWithHelper(ctx context.Context, hangUp func(), s *game.Session, kbd *dos.Input, lim game.Limits) error {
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
	go helperKeys(kbd, tty, hangUp)
	err := game.Run(ctx, s, lim)
	out.Write([]byte(dos.LocalScreenReset + "\x1b[2J\x1b[H"))
	return err
}

// helperKeys types stdin on the helper PC's keyboard. Ctrl-] hangs up:
// the keyboard closes, the line drops and both programs end.
func helperKeys(kbd *dos.Input, tty bool, hangUp func()) {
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
				hangUp() // closes kbd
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
