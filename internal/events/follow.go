package events

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"os"
	"time"
)

// followPoll is how often Follow looks for lines appended to a file.
const followPoll = 100 * time.Millisecond

// maxLine is the longest command line taken.
const maxLine = 64 * 1024

// Follow reads commands, one JSON line each, from the file or FIFO at
// path until the log is closed, passing them to Command.
//
// A regular file is followed like tail -f: lines already in it are
// skipped (they were for an earlier session), and it is created empty
// if missing, so a helper or a shell can append with >>. If it is
// truncated, reading starts again at the top. A FIFO is opened for
// reading and writing, so it neither blocks waiting for a writer nor
// ends when one closes.
func (l *Log) Follow(path string) error {
	if l == nil {
		return errors.New("no event log")
	}
	st, err := os.Stat(path)
	var f *os.File
	switch {
	case errors.Is(err, fs.ErrNotExist):
		f, err = os.OpenFile(path, os.O_RDONLY|os.O_CREATE, 0o644)
	case err != nil:
	case st.Mode()&fs.ModeNamedPipe != 0:
		f, err = os.OpenFile(path, os.O_RDWR, 0)
		if err == nil {
			go l.readPipe(f)
		}
		return err
	default:
		f, err = os.Open(path)
		if err == nil {
			_, err = f.Seek(0, io.SeekEnd)
		}
	}
	if err != nil {
		return err
	}
	go l.tail(f)
	return nil
}

// readPipe passes a FIFO's lines to Command. A blocked read outlives
// Close; it ends with the process.
func (l *Log) readPipe(f *os.File) {
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, maxLine)
	for sc.Scan() {
		select {
		case <-l.done:
			return
		default:
		}
		l.Command(sc.Bytes())
	}
}

// tail passes each complete line appended to f to Command, polling for
// more at the end of the file.
func (l *Log) tail(f *os.File) {
	defer f.Close()
	r := bufio.NewReader(f)
	var partial []byte
	tick := time.NewTicker(followPoll)
	defer tick.Stop()
	for {
		line, err := r.ReadBytes('\n')
		partial = append(partial, line...)
		if err == nil {
			l.Command(partial)
			partial = partial[:0]
			continue
		}
		if err != io.EOF {
			return
		}
		if len(partial) > maxLine {
			l.reject("", "line too long", partial)
			partial = partial[:0]
		}
		select {
		case <-l.done:
			return
		case <-tick.C:
		}
		// Truncated (say by > instead of >>): start again at the top.
		pos, perr := f.Seek(0, io.SeekCurrent)
		if st, serr := f.Stat(); perr == nil && serr == nil && st.Size() < pos {
			f.Seek(0, io.SeekStart)
			r.Reset(f)
			partial = partial[:0]
		}
	}
}
