// Package implode decompresses legacy PKZIP 1.x compression methods that
// Go's archive/zip does not support: method 6 ("Imploding") and method 1
// ("Shrinking"). See PKWARE APPNOTE.TXT.
package implode

import (
	"fmt"
	"io"
	"sort"
)

// Compression method identifiers.
const (
	MethodShrink  uint16 = 1
	MethodImplode uint16 = 6
)

const (
	flag8KDict   = 1 << 1 // general purpose bit 1: 8K sliding dictionary
	flagLitTree  = 1 << 2 // general purpose bit 2: literal tree present
	windowSize   = 8192
	windowMask   = windowSize - 1
	maxCodeBits  = 16
	invalidEntry = 0xFFFF
)

// sfTree is a Shannon-Fano decoding table indexed by the next maxLen
// stream bits (LSB-first).
type sfTree struct {
	maxLen uint
	sym    []uint16 // symbol per index, or invalidEntry
	length []uint8  // code length per index
}

// shannonFanoCodes assigns codes to symbols with the given bit lengths
// following the APPNOTE procedure. Returned codes are MSB-first and
// left-aligned in 16 bits, exactly as the APPNOTE's ShannonCode() vector
// (before bit reversal).
func shannonFanoCodes(lengths []uint8) []uint16 {
	order := make([]int, len(lengths))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		return lengths[order[a]] < lengths[order[b]]
	})
	codes := make([]uint16, len(lengths))
	var code, inc uint32
	var last uint8
	for i := len(order) - 1; i >= 0; i-- {
		sym := order[i]
		code += inc
		if lengths[sym] != last {
			last = lengths[sym]
			inc = 1 << (16 - uint(last))
		}
		codes[sym] = uint16(code)
	}
	return codes
}

func reverseBits(v uint32, n uint) uint32 {
	var r uint32
	for i := uint(0); i < n; i++ {
		r = r<<1 | v&1
		v >>= 1
	}
	return r
}

// newSFTree builds a decoding table from bit lengths.
func newSFTree(lengths []uint8) (*sfTree, error) {
	var maxLen uint
	for _, l := range lengths {
		if l == 0 || l > maxCodeBits {
			return nil, ErrCorrupt
		}
		maxLen = max(maxLen, uint(l))
	}
	codes := shannonFanoCodes(lengths)
	t := &sfTree{
		maxLen: maxLen,
		sym:    make([]uint16, 1<<maxLen),
		length: make([]uint8, 1<<maxLen),
	}
	for i := range t.sym {
		t.sym[i] = invalidEntry
	}
	for sym, l := range lengths {
		n := uint(l)
		// Top n bits of the code, reversed because the stream is LSB-first.
		rc := reverseBits(uint32(codes[sym])>>(16-n), n)
		for idx := rc; idx < uint32(len(t.sym)); idx += 1 << n {
			if t.sym[idx] != invalidEntry {
				return nil, ErrCorrupt // overlapping codes
			}
			t.sym[idx] = uint16(sym)
			t.length[idx] = l
		}
	}
	return t, nil
}

func (t *sfTree) decode(b *bitReader) (int, error) {
	idx := b.peek(t.maxLen)
	if t.sym[idx] == invalidEntry {
		return 0, ErrCorrupt
	}
	b.consume(uint(t.length[idx]))
	return int(t.sym[idx]), b.err
}

// readTree reads a compressed bit-length table for n symbols.
func readTree(b *bitReader, n int) (*sfTree, error) {
	count := int(b.bits(8)) + 1
	lengths := make([]uint8, 0, n)
	for i := 0; i < count; i++ {
		v := b.bits(8)
		reps := int(v>>4) + 1
		l := uint8(v&0x0F) + 1
		if len(lengths)+reps > n {
			return nil, ErrCorrupt
		}
		for j := 0; j < reps; j++ {
			lengths = append(lengths, l)
		}
	}
	if b.err != nil {
		return nil, b.err
	}
	if len(lengths) != n {
		return nil, ErrCorrupt
	}
	return newSFTree(lengths)
}

// exploder is a streaming decompressor for method 6.
type exploder struct {
	br       *bitReader
	lit      *sfTree // nil if literals are stored raw
	length   *sfTree
	dist     *sfTree
	distLow  uint // raw low distance bits: 6 (4K) or 7 (8K)
	minMatch int
	window   [windowSize]byte
	pos      int64 // total bytes produced
	size     int64 // expected uncompressed size
	matchLen int   // bytes remaining in the current match
	matchOff int   // distance of the current match
	err      error
	inited   bool
}

// NewReader returns a reader that explodes method 6 data from r. flags is
// the zip general purpose bit flag and uncompressedSize the expected output
// length; decoding stops once that many bytes have been produced.
func NewReader(r io.Reader, flags uint16, uncompressedSize int64) io.ReadCloser {
	e := &exploder{br: newBitReader(r), size: uncompressedSize, distLow: 6, minMatch: 2}
	if flags&flag8KDict != 0 {
		e.distLow = 7
	}
	if flags&flagLitTree != 0 {
		e.minMatch = 3
		e.lit = &sfTree{} // placeholder; read in init
	}
	return e
}

func (e *exploder) init() error {
	var err error
	if e.lit != nil {
		if e.lit, err = readTree(e.br, 256); err != nil {
			return fmt.Errorf("implode: literal tree: %w", err)
		}
	}
	if e.length, err = readTree(e.br, 64); err != nil {
		return fmt.Errorf("implode: length tree: %w", err)
	}
	if e.dist, err = readTree(e.br, 64); err != nil {
		return fmt.Errorf("implode: distance tree: %w", err)
	}
	return nil
}

// next decodes one token, emitting a literal into the window or setting up
// a pending match. It returns the literal byte and true for a literal.
func (e *exploder) next() (byte, bool, error) {
	b := e.br
	if b.bits(1) == 1 {
		if e.lit == nil {
			v := b.bits(8)
			return byte(v), true, b.err
		}
		v, err := e.lit.decode(b)
		return byte(v), true, err
	}
	low := b.bits(e.distLow)
	high, err := e.dist.decode(b)
	if err != nil {
		return 0, false, err
	}
	l, err := e.length.decode(b)
	if err != nil {
		return 0, false, err
	}
	if l == 63 {
		l += int(b.bits(8))
	}
	e.matchOff = (high<<e.distLow | int(low)) + 1
	e.matchLen = l + e.minMatch
	return 0, false, b.err
}

func (e *exploder) Read(p []byte) (int, error) {
	if e.err != nil {
		return 0, e.err
	}
	if !e.inited {
		e.inited = true
		if err := e.init(); err != nil {
			e.err = err
			return 0, err
		}
	}
	n := 0
	for n < len(p) && e.pos < e.size {
		var c byte
		if e.matchLen > 0 {
			// Window starts zeroed, so references before the start of
			// output yield zeros.
			c = e.window[(e.pos-int64(e.matchOff))&windowMask]
			e.matchLen--
		} else {
			lit, ok, err := e.next()
			if err != nil {
				e.err = err
				return n, err
			}
			if !ok {
				continue
			}
			c = lit
		}
		e.window[e.pos&windowMask] = c
		e.pos++
		p[n] = c
		n++
	}
	if e.pos >= e.size {
		e.err = io.EOF
		if n == 0 {
			return 0, io.EOF
		}
	}
	return n, nil
}

func (e *exploder) Close() error { return nil }
