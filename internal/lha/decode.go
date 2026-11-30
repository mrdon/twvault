package lha

import "errors"

var errCorrupt = errors.New("corrupt data")

// bitReader reads MSB-first bits; past the end it yields zeros.
type bitReader struct {
	b   []byte
	pos int // bit position
}

func (r *bitReader) bits(n int) int {
	v := 0
	for i := 0; i < n; i++ {
		v <<= 1
		if byteIdx := r.pos >> 3; byteIdx < len(r.b) && r.b[byteIdx]&(0x80>>(r.pos&7)) != 0 {
			v |= 1
		}
		r.pos++
	}
	return v
}

func (r *bitReader) overrun() bool { return r.pos > len(r.b)*8+64 }

// huffman is a canonical code built from code lengths (shorter codes
// first, ties by symbol order), as LHA's make_table assigns them.
type huffman struct {
	count  [17]int
	symbol []int
	single int // >= 0 when the table holds one zero-length code
}

func newHuffman(lens []int) (*huffman, error) {
	h := &huffman{single: -1}
	for _, l := range lens {
		if l > 16 {
			return nil, errCorrupt
		}
		h.count[l]++
	}
	h.count[0] = 0
	var offs [18]int
	for l := 1; l <= 16; l++ {
		offs[l+1] = offs[l] + h.count[l]
	}
	h.symbol = make([]int, offs[17])
	for s, l := range lens {
		if l > 0 {
			h.symbol[offs[l]] = s
			offs[l]++
		}
	}
	return h, nil
}

func singleHuffman(sym int) *huffman { return &huffman{single: sym} }

func (h *huffman) decode(r *bitReader) (int, error) {
	if h.single >= 0 {
		return h.single, nil
	}
	code, first, index := 0, 0, 0
	for l := 1; l <= 16; l++ {
		code |= r.bits(1)
		n := h.count[l]
		if code-first < n {
			return h.symbol[index+code-first], nil
		}
		index += n
		first = (first + n) << 1
		code <<= 1
	}
	return 0, errCorrupt
}

const (
	numC  = 510 // literal/length alphabet
	numT  = 19  // code-length alphabet
	cBits = 9
	tBits = 5
)

// readPtLen reads code lengths for the length or position tree.
func readPtLen(r *bitReader, nn, nbit, special int) (*huffman, error) {
	n := r.bits(nbit)
	if n == 0 {
		return singleHuffman(r.bits(nbit)), nil
	}
	if n > nn {
		return nil, errCorrupt
	}
	lens := make([]int, nn)
	for i := 0; i < n; {
		c := r.bits(3)
		if c == 7 {
			for r.bits(1) == 1 {
				c++
				if c > 16 {
					return nil, errCorrupt
				}
			}
		}
		lens[i] = c
		i++
		if i == special {
			for z := r.bits(2); z > 0 && i < nn; z-- {
				lens[i] = 0
				i++
			}
		}
	}
	return newHuffman(lens)
}

func readCLen(r *bitReader, pt *huffman) (*huffman, error) {
	n := r.bits(cBits)
	if n == 0 {
		return singleHuffman(r.bits(cBits)), nil
	}
	if n > numC {
		return nil, errCorrupt
	}
	lens := make([]int, numC)
	for i := 0; i < n; {
		c, err := pt.decode(r)
		if err != nil {
			return nil, err
		}
		if c > 2 {
			lens[i] = c - 2
			i++
			continue
		}
		run := 1
		switch c {
		case 1:
			run = r.bits(4) + 3
		case 2:
			run = r.bits(cBits) + 20
		}
		for ; run > 0 && i < n; run-- {
			lens[i] = 0
			i++
		}
	}
	return newHuffman(lens)
}

// decodeLH decodes an -lh4- .. -lh7- stream of the given output size.
func decodeLH(src []byte, size int64, dicbit, pbit int) ([]byte, error) {
	np := dicbit + 1
	if dicbit == 12 {
		np = 14
	}
	r := &bitReader{b: src}
	out := make([]byte, 0, size)
	for int64(len(out)) < size {
		block := r.bits(16)
		pt, err := readPtLen(r, numT, tBits, 3)
		if err != nil {
			return nil, err
		}
		ct, err := readCLen(r, pt)
		if err != nil {
			return nil, err
		}
		pp, err := readPtLen(r, np, pbit, -1)
		if err != nil {
			return nil, err
		}
		for ; block > 0 && int64(len(out)) < size; block-- {
			c, err := ct.decode(r)
			if err != nil {
				return nil, err
			}
			if c < 256 {
				out = append(out, byte(c))
				continue
			}
			length := c - 256 + 3
			p, err := pp.decode(r)
			if err != nil {
				return nil, err
			}
			if p > 1 {
				p = 1<<(p-1) + r.bits(p-1)
			}
			from := len(out) - p - 1
			if from < 0 {
				return nil, errCorrupt
			}
			for i := 0; i < length && int64(len(out)) < size; i++ {
				out = append(out, out[from+i])
			}
		}
		if r.overrun() {
			return nil, errCorrupt
		}
	}
	return out, nil
}
