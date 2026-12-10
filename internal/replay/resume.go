package replay

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"time"

	"github.com/mrdon/twvault/internal/dos"
)

// Resuming a session (docs/replay.md, "Resuming a run") writes a new
// recording rather than appending to the old one: the old file may end
// in an end event or a torn gzip block (the process died), and blobs are
// written once. The new file has the old one's header and snapshot, the
// old journal up to where the run stopped (Tee), then the live run.

// CreateFrom starts a recording at path with r's header and snapshot, for
// a resumed run of r's session. r's file must be another path.
func CreateFrom(path string, r *Reader) (*Writer, error) {
	hj, err := json.Marshal(r.h)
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
	pre.Write(binary.AppendUvarint(nil, uint64(len(r.snap))))
	pre.Write(r.snap)
	if _, err := f.Write(pre.Bytes()); err != nil {
		f.Close()
		return nil, err
	}
	return newWriter(f), nil
}

// Tee replays r while copying its journal into w, all but an end event
// that is not the program's exit: where the old run stopped is not where
// the resumed one ends.
func Tee(r dos.JournalReader, w *Writer) dos.JournalReader { return &tee{r, w} }

type tee struct {
	r dos.JournalReader
	w *Writer
}

func (t *tee) Next() (dos.JournalEvent, error) {
	e, err := t.r.Next()
	if err == nil && (e.Kind != dos.JEnd || e.Val == 0) {
		t.w.batch = true // a catch-up need not flush per keystroke
		err = t.w.Put(e)
	}
	return e, err
}

// Live ends a Tee's catch-up: the journal is flushed now and, from here
// on, at every keystroke again.
func (w *Writer) Live() error {
	w.batch = false
	if w.err == nil {
		w.err = w.flush()
	}
	w.flushT = time.Now()
	return w.err
}
