package implode

import (
	"bufio"
	"errors"
	"io"
)

// ErrCorrupt is returned when compressed data is malformed.
var ErrCorrupt = errors.New("implode: corrupt compressed data")

// bitReader reads bits LSB-first, as used by PKZIP's Implode and Shrink.
// Reads past the end of input are padded with zero bits so that table
// lookups may peek ahead; consuming padded bits yields io.ErrUnexpectedEOF.
type bitReader struct {
	r     io.ByteReader
	buf   uint64
	n     uint // valid bits in buf (including padding)
	pad   uint // zero padding bits at the top of buf
	err   error
	ioErr error
}

func newBitReader(r io.Reader) *bitReader {
	br, ok := r.(io.ByteReader)
	if !ok {
		br = bufio.NewReader(r)
	}
	return &bitReader{r: br}
}

// fill ensures at least need (<= 56) bits are buffered.
func (b *bitReader) fill(need uint) {
	for b.n < need {
		c, err := b.r.ReadByte()
		if err != nil {
			if err != io.EOF && b.ioErr == nil {
				b.ioErr = err
			}
			c = 0
			b.pad += 8
		}
		b.buf |= uint64(c) << b.n
		b.n += 8
	}
}

// peek returns the next n bits without consuming them.
func (b *bitReader) peek(n uint) uint32 {
	b.fill(n)
	return uint32(b.buf & (1<<n - 1))
}

// consume drops n already-buffered bits.
func (b *bitReader) consume(n uint) {
	b.buf >>= n
	b.n -= n
	if b.n < b.pad && b.err == nil {
		b.err = b.ioErr
		if b.err == nil {
			b.err = io.ErrUnexpectedEOF
		}
	}
}

// bits reads and consumes n bits.
func (b *bitReader) bits(n uint) uint32 {
	v := b.peek(n)
	b.consume(n)
	return v
}
