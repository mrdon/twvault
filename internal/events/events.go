// Package events writes a game session as a stream of JSON lines, one
// event per line, for helpers and UIs to consume instead of scraping the
// terminal. docs/events.md specifies the stream; schema.go holds its
// types.
//
// The stream has layers: L0 raw file I/O (only when Options.Raw is set,
// since it shows data the player was never shown), L1 turns (what the
// player sent and saw, the rendered screen and the prompt), and L2
// semantic events (status, sector, port, msg, notice) from a per-version
// Decoder.
package events

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"io"
	"sync"
	"time"

	"github.com/mrdon/twvault/internal/screen"
)

// MaxData is how many bytes of a read or write are included as data;
// "truncated" marks larger ones.
const MaxData = 4096

// Options choose what a log includes.
type Options struct {
	// Raw includes L0 file events, with the data the game read and
	// wrote. Off by default: it reveals the whole universe.
	Raw bool
}

// Log is an event stream. A nil *Log discards everything, so callers need
// not check whether logging is on.
type Log struct {
	mu    sync.Mutex
	w     *bufio.Writer
	opts  Options
	start time.Time
	seq   int64
	out   bytes.Buffer // game output since the last turn
	keys  bytes.Buffer // player keys since the last turn
	file  *fileOp      // a read or write still being extended
	scr   *screen.Screen
	dec   Decoder

	// Turn splitting (turn.go): how much of out and keys the last wait
	// looked at, and when a turn of nothing but echo was last held back.
	seenOut, seenKeys int
	heldSince         time.Time
	echoTimeout       time.Duration
	now               func() time.Time

	// The input channel (commands.go).
	input      func([]byte) // types keys into the game
	wake       func()       // ends the machine's idle sleep (SetWake)
	sends      []queued     // accepted, not yet typed
	inFlight   bool         // a send was typed and its turn is not yet cut
	replyTo    string       // that send's id
	prompt     string       // the last turn's prompt kind
	promptLine string       // and its line
	exited     bool
	done       chan struct{} // closed by Close, stops Follow

	// Named actions (action.go).
	acts   Actions  // the version's, or nil
	active *running // the action under way

	onTurn func(seq int64) // see OnTurn
}

type fileOp struct {
	typ, name string
	off       int64
	n         int // bytes in total, maybe more than len(data)
	data      []byte
}

// New returns a log writing to w.
func New(w io.Writer, opts Options) *Log {
	return &Log{w: bufio.NewWriter(w), opts: opts, start: time.Now(),
		scr: screen.New(screen.Width, screen.Height), echoTimeout: EchoTimeout,
		now: time.Now, done: make(chan struct{})}
}

// SetClock has the log take the time for the echo timeout and send
// timeouts from now, the game machine's clock, so that a replayed session
// (see docs/replay.md) cuts its turns where the original did.
func (l *Log) SetClock(now func() time.Time) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	// Deadlines already set (a command accepted before the machine
	// started) keep the time they had left: the machine's clock is on
	// the game's calendar, which can be days from the wall's.
	if l.now != nil {
		shift := now().Sub(l.now())
		for i := range l.sends {
			if !l.sends[i].deadline.IsZero() {
				l.sends[i].deadline = l.sends[i].deadline.Add(shift)
			}
		}
		if a := l.active; a != nil && !a.deadline.IsZero() {
			a.deadline = a.deadline.Add(shift)
		}
	}
	l.now = now
}

// OnTurn has f called (with the log locked) after each turn is written,
// with its seq; nil stops it. A replay uses it to stop at a turn.
func (l *Log) OnTurn(f func(seq int64)) {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.onTurn = f
	l.mu.Unlock()
}

// Start writes the start event and picks the decoder for the version.
func (l *Log) Start(version, player string, node int) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.dec = decoderFor(Session{Version: version, Player: player})
	l.acts = actionsFor(Session{Version: version, Player: player})
	l.emit(TypeStart, &Start{Game: "tw2002", Version: version, Player: player,
		Node: node, Raw: l.opts.Raw})
}

// Exit writes any pending turn, rejects sends never typed, and writes
// the exit event. Commands after it are ignored: exit ends the stream.
func (l *Log) Exit() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.exited {
		return
	}
	l.flushTurn()
	l.stopActive(ReasonExited, "the game exited")
	for _, q := range l.sends {
		if q.act != nil {
			l.endQueued(q, ReasonExited, "the game exited before the action started")
			continue
		}
		l.emit(TypeError, &CmdError{ID: q.id, Error: "the game exited before the keys were typed"})
	}
	l.sends = nil
	l.exited = true
	l.emit(TypeExit, &Exit{})
}

// emit writes an event after any pending file event.
func (l *Log) emit(typ string, e Event) {
	l.flushFile()
	l.write(typ, e)
}

func (l *Log) write(typ string, e Event) {
	h := e.header()
	h.V, h.T, h.Type = Version, time.Since(l.start).Milliseconds(), typ
	b, err := json.Marshal(e)
	if err != nil {
		return
	}
	l.w.Write(b)
	l.w.WriteByte('\n')
	l.w.Flush() // so the stream can be tailed live
}

// Opened records a file opened (typ "open") or closed ("close").
func (l *Log) Opened(typ, name string, handle int) {
	if l == nil || !l.opts.Raw {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.emit(typ, &File{File: name, Handle: &handle})
}

// Locked records a record lock taken ("lock") or released ("unlock").
func (l *Log) Locked(typ, name string, off, n int64) {
	if l == nil || !l.opts.Raw {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.emit(typ, &File{File: name, Off: &off, Len: &n})
}

// File records a read ("read") or write ("write") at offset off.
func (l *Log) File(typ, name string, off int64, data []byte) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.dec != nil && len(data) > 0 {
		l.dec.File(FileOp{Write: typ == TypeWrite, Name: name, Off: off, Data: data})
	}
	if !l.opts.Raw {
		return
	}
	// Back-to-back reads (or writes) continuing through the same file
	// are merged, so a text file read a byte at a time is one event.
	if f := l.file; f != nil && f.typ == typ && f.name == name && f.off+int64(f.n) == off {
		f.n += len(data)
		if room := MaxData - len(f.data); room > 0 {
			f.data = append(f.data, data[:min(room, len(data))]...)
		}
		return
	}
	l.flushFile()
	l.file = &fileOp{typ: typ, name: name, off: off, n: len(data),
		data: append([]byte(nil), data[:min(MaxData, len(data))]...)}
}

// flushFile writes the pending file event.
func (l *Log) flushFile() {
	f := l.file
	if f == nil {
		return
	}
	l.file = nil
	n := int64(f.n)
	l.write(f.typ, &File{File: f.name, Off: &f.off, Len: &n,
		Data: hex.EncodeToString(f.data), Truncated: f.n > len(f.data)})
}

// Output records bytes the game sent the player.
func (l *Log) Output(p []byte) {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.out.Write(p)
	l.scr.Write(p)
	l.mu.Unlock()
}

// Keys records bytes the player sent the game.
func (l *Log) Keys(p []byte) {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.keys.Write(p)
	l.mu.Unlock()
}

// Close writes any pending events and flushes the stream.
func (l *Log) Close() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.exited {
		l.flushTurn()
	}
	l.flushFile()
	l.w.Flush()
	select {
	case <-l.done:
	default:
		close(l.done)
	}
}
