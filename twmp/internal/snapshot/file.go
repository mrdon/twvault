package snapshot

import (
	"archive/zip"
	"bytes"
	"io"
	"io/fs"
)

// ReadFile reads one file from the top of a snapshot's game directory
// without restoring it, for a reader that needs only a data file (the
// end-of-game stats read old saves' TWDATA.DAT). A file the snapshot
// doesn't hold is fs.ErrNotExist: absent from the game, or the same as
// in the install, which a caller asking for a game's own data file
// takes as absent.
func ReadFile(data []byte, name string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if f.Name != name {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return io.ReadAll(rc)
	}
	return nil, fs.ErrNotExist
}
