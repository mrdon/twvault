// Package replay stores a game session so it can be run again exactly:
// a header, a snapshot of the game directory when the session started,
// and the machine's journal of everything the program observed from
// outside (dos.JournalEvent). docs/replay.md specifies the file.
package replay

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/mrdon/twvault/internal/dos"
)

// Format is the recording format version, in the header. Readers refuse
// other versions.
const Format = 1

// magic starts every recording.
const magic = "TWVREC1\n"

// maxSection bounds the header and snapshot lengths a reader accepts.
const maxSection = 1 << 30

// Header describes a recorded session: what ran, for whom, from when.
// Exe, Tail, Path and Env are exactly what the DOS program was started
// with, so a replay starts it the same way.
type Header struct {
	Format  int       `json:"format"`
	Twvault string    `json:"twvault,omitempty"` // twvault's build version
	Game    string    `json:"game"`              // "tw2002"
	Version string    `json:"version"`           // version ID, e.g. "1.03d"
	Player  string    `json:"player"`
	Node    int       `json:"node"`
	Start   time.Time `json:"start"` // the program's clock at the start, with its UTC offset
	Exe     string    `json:"exe"`
	Tail    string    `json:"tail"`
	Path    string    `json:"path"`
	Env     []string  `json:"env,omitempty"`
	// DirSHA256 identifies the starting game directory: see TreeHash.
	DirSHA256 string `json:"dir_sha256"`
}

// Writer writes a recording. It is a dos.JournalWriter.
type Writer struct {
	f      *os.File
	gz     *gzip.Writer
	bw     *bufio.Writer
	last   dos.JournalEvent // the previous event, for deltas
	lastTk int64            // the previous tick's time
	flushT time.Time
	err    error
	batch  bool // copying a journal (Tee): flush only every flushEvery
}

// flushEvery bounds how much of a session a crash can lose: the journal
// is flushed to the file at least this often, and at every keystroke.
const flushEvery = time.Second

// Create writes a recording's header and the snapshot of dir to path, and
// returns the Writer for its journal. h.Format and h.DirSHA256 are filled
// in.
func Create(path string, h Header, dir string) (*Writer, error) {
	snap, sum, err := Snapshot(dir)
	if err != nil {
		return nil, fmt.Errorf("snapshot %s: %w", dir, err)
	}
	h.Format, h.DirSHA256 = Format, sum
	hj, err := json.Marshal(h)
	if err != nil {
		return nil, err
	}
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	var pre bytes.Buffer
	pre.WriteString(magic)
	pre.Write(binary.AppendUvarint(nil, uint64(len(hj))))
	pre.Write(hj)
	pre.Write(binary.AppendUvarint(nil, uint64(len(snap))))
	pre.Write(snap)
	if _, err := f.Write(pre.Bytes()); err != nil {
		f.Close()
		return nil, err
	}
	return newWriter(f), nil
}

func newWriter(f *os.File) *Writer {
	gz, _ := gzip.NewWriterLevel(f, gzip.BestSpeed)
	return &Writer{f: f, gz: gz, bw: bufio.NewWriter(gz), flushT: time.Now()}
}

// Put appends an event to the journal.
func (w *Writer) Put(e dos.JournalEvent) error {
	if w.err != nil {
		return w.err
	}
	b := w.bw
	b.WriteByte(e.Kind)
	writeUvarint(b, e.At-w.last.At)
	switch e.Kind {
	case dos.JTick:
		writeVarint(b, e.Time-w.lastTk)
		writeUvarint(b, uint64(e.Val))
		w.lastTk = e.Time
	case dos.JKeys:
		writeUvarint(b, uint64(len(e.Keys)))
		for _, k := range e.Keys {
			writeUvarint(b, uint64(k))
		}
		if e.Closed {
			b.WriteByte(1)
		} else {
			b.WriteByte(0)
		}
	default:
		writeUvarint(b, uint64(e.Val))
	}
	w.last = e
	if (e.Kind == dos.JKeys && !w.batch) || e.Kind == dos.JEnd || time.Since(w.flushT) >= flushEvery {
		w.err = w.flush()
	}
	return w.err
}

func (w *Writer) flush() error {
	w.flushT = time.Now()
	if err := w.bw.Flush(); err != nil {
		return err
	}
	return w.gz.Flush()
}

// Close finishes the recording.
func (w *Writer) Close() error {
	err := w.err
	if err == nil {
		err = w.flush()
	}
	if cerr := w.gz.Close(); err == nil {
		err = cerr
	}
	if cerr := w.f.Close(); err == nil {
		err = cerr
	}
	return err
}

func writeUvarint(b *bufio.Writer, v uint64) { b.Write(binary.AppendUvarint(nil, v)) }
func writeVarint(b *bufio.Writer, v int64)   { b.Write(binary.AppendVarint(nil, v)) }

// Reader reads a recording. It is a dos.JournalReader.
type Reader struct {
	h      Header
	snap   []byte
	f      *os.File
	r      *bufio.Reader
	last   dos.JournalEvent
	lastTk int64
	ended  bool
}

// Open reads a recording's header and snapshot; Next then reads its
// journal.
func Open(path string) (*Reader, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	r, err := open(f)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return r, nil
}

func open(f *os.File) (*Reader, error) {
	br := bufio.NewReader(f)
	m := make([]byte, len(magic))
	if _, err := io.ReadFull(br, m); err != nil || string(m) != magic {
		return nil, errors.New("not a twvault recording")
	}
	hj, err := readSection(br)
	if err != nil {
		return nil, err
	}
	rd := &Reader{f: f}
	if err := json.Unmarshal(hj, &rd.h); err != nil {
		return nil, fmt.Errorf("header: %w", err)
	}
	if rd.h.Format != Format {
		return nil, fmt.Errorf("recording format %d, this twvault reads %d", rd.h.Format, Format)
	}
	if rd.snap, err = readSection(br); err != nil {
		return nil, err
	}
	gz, err := gzip.NewReader(br)
	if err != nil {
		return nil, fmt.Errorf("journal: %w", err)
	}
	rd.r = bufio.NewReader(gz)
	return rd, nil
}

func readSection(r *bufio.Reader) ([]byte, error) {
	n, err := binary.ReadUvarint(r)
	if err != nil || n > maxSection {
		return nil, errors.New("truncated recording")
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return nil, errors.New("truncated recording")
	}
	return b, nil
}

// Header is the recording's header.
func (r *Reader) Header() Header { return r.h }

// Restore unpacks the starting game directory into dir.
func (r *Reader) Restore(dir string) error {
	return restore(r.snap, dir, r.h.DirSHA256)
}

// Next reads the next journal event; io.EOF after the last. A recording
// cut short (the process died) ends at the last complete event.
func (r *Reader) Next() (dos.JournalEvent, error) {
	if r.ended {
		return dos.JournalEvent{}, io.EOF
	}
	e, err := r.next()
	if err != nil {
		r.ended = true
		if err == io.EOF || errors.Is(err, io.ErrUnexpectedEOF) {
			return dos.JournalEvent{}, io.EOF
		}
		return dos.JournalEvent{}, err
	}
	if e.Kind == dos.JEnd {
		r.ended = true // anything after is not part of the session
	}
	return e, nil
}

func (r *Reader) next() (dos.JournalEvent, error) {
	var e dos.JournalEvent
	k, err := r.r.ReadByte()
	if err != nil {
		return e, err
	}
	d, err := binary.ReadUvarint(r.r)
	if err != nil {
		return e, unexpected(err)
	}
	e.Kind, e.At = k, r.last.At+d
	switch k {
	case dos.JTick:
		dt, err := binary.ReadVarint(r.r)
		if err != nil {
			return e, unexpected(err)
		}
		v, err := binary.ReadUvarint(r.r)
		if err != nil {
			return e, unexpected(err)
		}
		e.Time, e.Val = r.lastTk+dt, uint32(v)
		r.lastTk = e.Time
	case dos.JKeys:
		n, err := binary.ReadUvarint(r.r)
		if err != nil || n > 1<<20 {
			return e, unexpected(err)
		}
		e.Keys = make([]uint32, n)
		for i := range e.Keys {
			v, err := binary.ReadUvarint(r.r)
			if err != nil {
				return e, unexpected(err)
			}
			e.Keys[i] = uint32(v)
		}
		c, err := r.r.ReadByte()
		if err != nil {
			return e, unexpected(err)
		}
		e.Closed = c != 0
	case dos.JPIT, dos.JFileTime, dos.JEnd:
		v, err := binary.ReadUvarint(r.r)
		if err != nil {
			return e, unexpected(err)
		}
		e.Val = uint32(v)
	default:
		return e, fmt.Errorf("journal: unknown event kind %d", k)
	}
	r.last = e
	return e, nil
}

func unexpected(err error) error {
	if err == nil || err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}

// Close closes the recording file.
func (r *Reader) Close() error { return r.f.Close() }
