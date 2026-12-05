// Package twdata is the layout of TradeWars 2002 v1.03d's data files:
// their names, where each kind of record sits, every field mapped so
// far and how it is encoded. It is the one place that knows them;
// everything that reads or writes the files (the event decoder, the
// census, settings, ship classes, twmp's Big Bang) goes through it.
//
// It decodes and encodes records and does nothing else: it has no idea
// who may see what. Fog of war (docs/events.md) is its callers' job: the
// event decoder decodes only the player's own records, and only the
// referee may read everyone's (package census).
//
// Records keep the bytes they were decoded from, and encoding writes
// the mapped fields over them, so unmapped bytes survive a round trip.
// Fields were mapped on the emulator by changing one thing in the game
// (or in TEDIT) and diffing the files; the 1993 "TWFiles Version Two"
// layout was a lead, but it is wrong in places, so nothing here relies
// on it alone. Each record's file says how its fields were found.
package twdata

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// The data files.
const (
	// DataFile holds the game records, players, sectors, ports and
	// planets, in 126-byte records.
	DataFile = "TWDATA.DAT"
	// ShipFile holds each player's ship, at the player's record number.
	ShipFile = "SHIPFILE.DAT"
	// StatsFile holds the ship classes' stats: the shipyard's catalog.
	StatsFile = "SHIPSTAT.DAT"
	// BankFile is the Galactic Bank. BIGBANG doesn't make it; the game
	// does once someone banks.
	BankFile = "GALABANK.DAT"
)

// Table is where one kind of record sits in its file.
type Table struct {
	File string
	Size int // bytes a record
	// Base is where record 0 would start, so record n is at
	// Base + n*Size; the records numbered First to Last are the table's.
	Base        int64
	First, Last int
}

// Offset is where record n starts.
func (t Table) Offset(n int) int64 { return t.Base + int64(n)*int64(t.Size) }

// Count is the records the table holds.
func (t Table) Count() int { return t.Last - t.First + 1 }

// End is where the table's last record ends.
func (t Table) End() int64 { return t.Offset(t.Last + 1) }

// Index is the record that starts at off, if one of the table's does.
func (t Table) Index(off int64) (int, bool) {
	d := off - t.Base
	if d < 0 || d%int64(t.Size) != 0 {
		return 0, false
	}
	n := int(d / int64(t.Size))
	return n, n >= t.First && n <= t.Last
}

// Bytes is record n in a file's contents, or nil if they end before it.
func (t Table) Bytes(file []byte, n int) []byte {
	o := t.Offset(n)
	if o < 0 || o+int64(t.Size) > int64(len(file)) {
		return nil
	}
	return file[o : o+int64(t.Size)]
}

// Kind is a table and its record type.
type Kind[R any] struct {
	Table
	Decode func(rec []byte) R
	Encode func(R) ([]byte, error)
}

// At decodes record n from a file's contents; ok is false if they end
// before it.
func (k Kind[R]) At(file []byte, n int) (r R, ok bool) {
	b := k.Bytes(file, n)
	if b == nil {
		return r, false
	}
	return k.Decode(b), true
}

// All decodes the table's records from a file's contents, First first,
// stopping where the contents end.
func (k Kind[R]) All(file []byte) []R {
	var out []R
	for n := k.First; n <= k.Last; n++ {
		r, ok := k.At(file, n)
		if !ok {
			break
		}
		out = append(out, r)
	}
	return out
}

// Read reads record n from the game in dir.
func (k Kind[R]) Read(dir string, n int) (R, error) {
	var r R
	f, err := os.Open(filepath.Join(dir, k.File))
	if err != nil {
		return r, err
	}
	defer f.Close()
	b := make([]byte, k.Size)
	if _, err := f.ReadAt(b, k.Offset(n)); err != nil {
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return r, fmt.Errorf("%s: %w", k.File, err)
	}
	return k.Decode(b), nil
}

// ReadAll reads every record of the table from the game in dir.
func (k Kind[R]) ReadAll(dir string) ([]R, error) {
	b, err := os.ReadFile(filepath.Join(dir, k.File))
	if err != nil {
		return nil, err
	}
	return k.All(b), nil
}

// Write replaces record n in the game in dir, leaving the rest of the
// file as it is. Run it only while no game program has the files open.
func (k Kind[R]) Write(dir string, n int, r R) error {
	b, err := k.Encode(r)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, k.File), os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.WriteAt(b, k.Offset(n)); err != nil {
		return err
	}
	return f.Close()
}

// firstErr runs each write and returns the first error.
func firstErr(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
