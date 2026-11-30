package implode

import "io"

const (
	shrinkMaxBits   = 13
	shrinkTableSize = 1 << shrinkMaxBits
	shrinkControl   = 256
	shrinkFirstFree = 257
	shrinkFree      = -1
)

// unshrinker is a streaming decompressor for method 1 (dynamic LZW with
// partial clearing).
type unshrinker struct {
	br       *bitReader
	codeSize uint
	parent   [shrinkTableSize]int32
	value    [shrinkTableSize]byte
	freeCode int
	oldCode  int
	first    byte   // first byte of the previous string
	stack    []byte // pending output, reversed
	pos      int64
	size     int64
	started  bool
	err      error
}

// NewShrinkReader returns a reader that unshrinks method 1 data from r,
// stopping after uncompressedSize bytes.
func NewShrinkReader(r io.Reader, uncompressedSize int64) io.ReadCloser {
	u := &unshrinker{br: newBitReader(r), codeSize: 9, size: uncompressedSize, freeCode: shrinkFirstFree}
	for i := range u.parent {
		u.parent[i] = shrinkFree
		if i < 256 {
			u.value[i] = byte(i)
		}
	}
	u.stack = make([]byte, 0, shrinkTableSize)
	return u
}

// partialClear frees every table entry that is not a prefix of another.
func (u *unshrinker) partialClear() {
	var hasChild [shrinkTableSize]bool
	for i := shrinkFirstFree; i < shrinkTableSize; i++ {
		if p := u.parent[i]; p != shrinkFree {
			hasChild[p] = true
		}
	}
	for i := shrinkFirstFree; i < shrinkTableSize; i++ {
		if !hasChild[i] {
			u.parent[i] = shrinkFree
		}
	}
	u.freeCode = shrinkFirstFree
	for u.freeCode < shrinkTableSize && u.parent[u.freeCode] != shrinkFree {
		u.freeCode++
	}
}

// step decodes one code onto the stack. It returns false when the code was
// a control code that produced no output.
func (u *unshrinker) step() (bool, error) {
	b := u.br
	code := int(b.bits(u.codeSize))
	if b.err != nil {
		return false, b.err
	}
	if !u.started {
		u.started = true
		if code > 255 {
			return false, ErrCorrupt
		}
		u.oldCode, u.first = code, byte(code)
		u.stack = append(u.stack, byte(code))
		return true, nil
	}
	if code == shrinkControl {
		switch b.bits(u.codeSize) {
		case 1:
			if u.codeSize >= shrinkMaxBits {
				return false, ErrCorrupt
			}
			u.codeSize++
		case 2:
			u.partialClear()
		default:
			return false, ErrCorrupt
		}
		return false, b.err
	}
	cur := code
	if code >= shrinkFirstFree && u.parent[code] == shrinkFree {
		// KwKwK: the code refers to the entry about to be created.
		u.stack = append(u.stack, u.first)
		code = u.oldCode
	}
	for guard := 0; code >= shrinkFirstFree; guard++ {
		if u.parent[code] == shrinkFree || guard >= shrinkTableSize {
			return false, ErrCorrupt
		}
		u.stack = append(u.stack, u.value[code])
		code = int(u.parent[code])
	}
	u.stack = append(u.stack, byte(code))
	u.first = byte(code)
	if u.freeCode < shrinkTableSize {
		u.parent[u.freeCode] = int32(u.oldCode)
		u.value[u.freeCode] = u.first
		for u.freeCode++; u.freeCode < shrinkTableSize && u.parent[u.freeCode] != shrinkFree; u.freeCode++ {
		}
	}
	u.oldCode = cur
	return true, nil
}

func (u *unshrinker) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) && u.pos < u.size {
		if len(u.stack) == 0 {
			if u.err != nil {
				return n, u.err
			}
			if _, err := u.step(); err != nil {
				u.err = err
				return n, err
			}
			continue
		}
		last := len(u.stack) - 1
		p[n] = u.stack[last]
		u.stack = u.stack[:last]
		u.pos++
		n++
	}
	if u.pos >= u.size && n == 0 {
		return 0, io.EOF
	}
	return n, nil
}

func (u *unshrinker) Close() error { return nil }
