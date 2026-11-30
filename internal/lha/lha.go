// Package lha extracts LHA/LZH archives, including DOS self-extracting
// ones (an LHA archive appended to an SFX stub). Methods -lh0- (stored)
// and -lh4- to -lh7- (LZSS + static Huffman) are supported.
package lha

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Entry is one archived file.
type Entry struct {
	Name     string
	Method   string // e.g. "-lh5-"
	Size     int64  // original size
	Modified time.Time
	CRC      uint16
	data     []byte // compressed bytes
}

// ErrNotLHA is returned when no LHA header is found.
var ErrNotLHA = errors.New("lha: no archive found")

// Parse finds the archive in b (skipping any SFX stub) and returns its entries.
func Parse(b []byte) ([]Entry, error) {
	off := findStart(b)
	if off < 0 {
		return nil, ErrNotLHA
	}
	var out []Entry
	for off < len(b) && b[off] != 0 {
		e, next, err := parseHeader(b, off)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
		off = next
	}
	return out, nil
}

// findStart returns the offset of the first plausible header.
func findStart(b []byte) int {
	for i := 0; i+22 < len(b); i++ {
		if b[i+2] != '-' || b[i+3] != 'l' || b[i+4] != 'h' || b[i+6] != '-' {
			continue
		}
		if _, _, err := parseHeader(b, i); err == nil {
			return i
		}
	}
	return -1
}

func headerSum(h []byte) byte {
	var s byte
	for _, c := range h {
		s += c
	}
	return s
}

func parseHeader(b []byte, off int) (Entry, int, error) {
	bad := fmt.Errorf("lha: bad header at %d", off)
	if off+22 > len(b) {
		return Entry{}, 0, bad
	}
	h := b[off:]
	level := h[20]
	e := Entry{Method: string(h[2:7])}
	packed := int64(binary.LittleEndian.Uint32(h[7:]))
	e.Size = int64(binary.LittleEndian.Uint32(h[11:]))
	stamp := binary.LittleEndian.Uint32(h[15:])
	var data int
	switch level {
	case 0, 1:
		size := int(h[0])
		if off+2+size > len(b) || headerSum(h[2:2+size]) != h[1] {
			return Entry{}, 0, bad
		}
		nl := int(h[21])
		if 22+nl+2 > 2+size {
			return Entry{}, 0, bad
		}
		e.Name = string(h[22 : 22+nl])
		e.CRC = binary.LittleEndian.Uint16(h[22+nl:])
		e.Modified = dosTime(stamp)
		data = 2 + size
		if level == 1 {
			// Extended headers follow and are counted in packed size.
			p := data - 2
			for {
				if off+p+2 > len(b) {
					return Entry{}, 0, bad
				}
				n := int(binary.LittleEndian.Uint16(h[p:]))
				if n == 0 {
					break
				}
				if off+p+2+n > len(b) || n < 3 {
					return Entry{}, 0, bad
				}
				e.applyExt(h[p+2 : p+2+n-2])
				p += n
				packed -= int64(n)
				data = p + 2
			}
		}
	case 2:
		total := int(binary.LittleEndian.Uint16(h[0:]))
		if off+total > len(b) || total < 26 {
			return Entry{}, 0, bad
		}
		e.CRC = binary.LittleEndian.Uint16(h[21:])
		e.Modified = time.Unix(int64(stamp), 0)
		p := 24
		for p+2 <= total {
			n := int(binary.LittleEndian.Uint16(h[p:]))
			if n == 0 {
				break
			}
			if p+n > total || n < 3 {
				return Entry{}, 0, bad
			}
			e.applyExt(h[p+2 : p+n])
			p += n
		}
		data = total
	default:
		return Entry{}, 0, bad
	}
	end := int64(off+data) + packed
	if packed < 0 || end > int64(len(b)) {
		return Entry{}, 0, bad
	}
	e.data = b[off+data : end]
	return e, int(end), nil
}

// applyExt handles an extended header (type byte followed by payload).
func (e *Entry) applyExt(x []byte) {
	if len(x) == 0 {
		return
	}
	switch x[0] {
	case 0x01:
		e.Name = string(x[1:])
	case 0x02:
		dir := strings.ReplaceAll(string(x[1:]), "\xff", "/")
		e.Name = strings.TrimSuffix(dir, "/") + "/" + e.Name
	}
}

func dosTime(v uint32) time.Time {
	t, d := v&0xFFFF, v>>16
	return time.Date(int(d>>9)+1980, time.Month(d>>5&15), int(d&31),
		int(t>>11), int(t>>5&63), int(t&31)*2, 0, time.Local)
}

// Decode returns the entry's uncompressed contents, verified by CRC-16.
func (e Entry) Decode() ([]byte, error) {
	var out []byte
	var err error
	switch e.Method {
	case "-lh0-", "-lz4-":
		out = e.data
	case "-lh4-":
		out, err = decodeLH(e.data, e.Size, 12, 4)
	case "-lh5-":
		out, err = decodeLH(e.data, e.Size, 13, 4)
	case "-lh6-":
		out, err = decodeLH(e.data, e.Size, 15, 5)
	case "-lh7-":
		out, err = decodeLH(e.data, e.Size, 16, 5)
	default:
		return nil, fmt.Errorf("lha: %s: unsupported method %s", e.Name, e.Method)
	}
	if err != nil {
		return nil, fmt.Errorf("lha: %s: %w", e.Name, err)
	}
	if int64(len(out)) != e.Size {
		return nil, fmt.Errorf("lha: %s: size mismatch", e.Name)
	}
	if crc16(out) != e.CRC {
		return nil, fmt.Errorf("lha: %s: checksum error", e.Name)
	}
	return out, nil
}

// Is reports whether b contains an LHA archive (plain or self-extracting).
func Is(b []byte) bool { return findStart(b) >= 0 }

// Extract unpacks every entry of the archive b under dst. Names are kept
// as stored; absolute paths and ".." components are rejected.
func Extract(b []byte, dst string) error {
	entries, err := Parse(b)
	if err != nil {
		return err
	}
	for _, e := range entries {
		rel := filepath.FromSlash(strings.ReplaceAll(e.Name, `\`, "/"))
		if e.Name == "" || !filepath.IsLocal(rel) || bytes.ContainsRune([]byte(e.Name), 0) {
			return fmt.Errorf("lha: unsafe path %q", e.Name)
		}
		data, err := e.Decode()
		if err != nil {
			return err
		}
		path := filepath.Join(dst, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return err
		}
		if !e.Modified.IsZero() {
			os.Chtimes(path, e.Modified, e.Modified)
		}
	}
	return nil
}

// crc16 is the ARC CRC-16 (polynomial 0xA001, reflected) LHA uses.
func crc16(b []byte) uint16 {
	var c uint16
	for _, x := range b {
		c ^= uint16(x)
		for i := 0; i < 8; i++ {
			if c&1 != 0 {
				c = c>>1 ^ 0xA001
			} else {
				c >>= 1
			}
		}
	}
	return c
}
