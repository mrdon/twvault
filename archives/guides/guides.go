// Package guides holds the player guides written for TradeWars 2002
// v1.03 and v1.03d, kept so the vault can show them instead of linking
// to sites that may vanish. Each file is a byte-for-byte copy of the
// text as distributed (freely, on BBSes and FidoNet); only text and
// documents are kept, never the programs some archives shipped with.
// The Martech documents are not copied: they are read from the 1.03
// distribution the vault already bundles (archives/tw2002).
//
// See archives/README.md for where each came from.
package guides

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/mrdon/twvault/archives"
	"github.com/mrdon/twvault/internal/implode"
	"github.com/mrdon/twvault/internal/lha"
	"github.com/mrdon/twvault/internal/term"
	"golang.org/x/text/encoding/charmap"
)

// FS holds the copied guide files, e.g. "iagowm11/IAGO".
//
//go:embed iagowm11 103dbugs twbible1 twinfo twtips12 compupgr twkiller
var FS embed.FS

// Guide is one guide as it circulated: a file or a set of files from
// one archive or one message thread.
type Guide struct {
	ID      string // the reader page's name
	Title   string
	Authors string
	Date    string // as the guide dates itself (or its files do)
	Summary string // one line for the list, in our words
	// Sources are where this copy was fetched, then any other place the
	// guide is kept or described.
	Sources []string
	// Archive is the distribution archive the files came from and its
	// SHA-256, when they came from one.
	Archive, ArchiveSHA256 string
	// Write marks a Windows Write document (text in Windows-1252);
	// everything else is DOS text in code page 437.
	Write bool
	Files []File
}

// File is one guide file and the SHA-256 of its original bytes. Name
// is a path in FS, or ARCHIVE!MEMBER[!MEMBER] for a file read out of a
// bundled game archive (archives.FS).
type File struct {
	Name, SHA256 string
}

// Base is the file's own name, as it was distributed.
func (f File) Base() string {
	if i := strings.LastIndexByte(f.Name, '!'); i >= 0 {
		return f.Name[i+1:]
	}
	return path.Base(f.Name)
}

// Read returns the file's original bytes, checked against its SHA-256.
func (f File) Read() ([]byte, error) {
	var data []byte
	var err error
	if parts := strings.Split(f.Name, "!"); len(parts) > 1 {
		data, err = archives.FS.ReadFile(parts[0])
		for _, name := range parts[1:] {
			if err != nil {
				break
			}
			data, err = member(data, name)
		}
	} else {
		data, err = FS.ReadFile(f.Name)
	}
	if err != nil {
		return nil, fmt.Errorf("guide file %s: %w", f.Name, err)
	}
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); got != f.SHA256 {
		return nil, fmt.Errorf("guide file %s: checksum mismatch (got %s)", f.Name, got)
	}
	return data, nil
}

// member extracts one file from a zip, or from an LHA archive or
// self-extractor (the 1.03 distribution and its TWSUPP.EXE are both).
func member(archive []byte, name string) ([]byte, error) {
	if zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive))); err == nil {
		for _, f := range zr.File {
			if strings.EqualFold(path.Base(f.Name), name) {
				r, err := implode.Open(f)
				if err != nil {
					return nil, err
				}
				defer r.Close()
				return io.ReadAll(r)
			}
		}
		return nil, fmt.Errorf("%s not in archive", name)
	}
	entries, err := lha.Parse(archive)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if strings.EqualFold(path.Base(e.Name), name) {
			return e.Decode()
		}
	}
	return nil, fmt.Errorf("%s not in archive", name)
}

// Text is the file as it reads on screen, in UTF-8: CP437 decoded (or,
// for a Write document, its text run in Windows-1252), line ends as
// "\n", the DOS end-of-file mark dropped and a form feed turned into a
// line break. The original bytes stay available from Read.
func (g Guide) Text(data []byte) (string, error) {
	if g.Write {
		return writeText(data)
	}
	data = bytes.TrimRight(data, "\x1a")
	var b strings.Builder
	for _, c := range data {
		switch c {
		case '\r':
		case '\n', '\t':
			b.WriteByte(c)
		case '\f':
			b.WriteByte('\n')
		default:
			b.WriteString(term.Glyphs[c])
		}
	}
	return b.String(), nil
}

// writeText pulls the text out of a Windows Write (.WRI) file: a
// 128-byte header, then the text up to fcMac (header offset 14); the
// formatting that follows is left out.
func writeText(data []byte) (string, error) {
	if len(data) < 128 || binary.LittleEndian.Uint16(data) != 0xbe31 {
		return "", fmt.Errorf("not a Windows Write file")
	}
	end := int(binary.LittleEndian.Uint32(data[14:]))
	if end < 128 || end > len(data) {
		return "", fmt.Errorf("write file: bad text length %d", end)
	}
	s, err := charmap.Windows1252.NewDecoder().Bytes(data[128:end])
	if err != nil {
		return "", err
	}
	return strings.ReplaceAll(string(s), "\r\n", "\n"), nil
}
