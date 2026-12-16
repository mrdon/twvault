// Package ending builds a game's ending movies: DOS ANSI-BBS byte
// streams, the bytes a door would have sent down the modem (CP437
// characters, ANSI.SYS colour, SGR 0/1/30-37/40-47 only, and cursor
// moves). It is a port of the approved JavaScript prototype
// (dist/victory: ansi.js, sequences.js, endings.js); its output must
// stay byte for byte what the prototype made, so the art, colours,
// timings and words here are the prototype's.
//
// A Stream is a list of ops: bytes, a pause the door took, a wait for
// a key, or a mark naming a point. Pace times it into chunks at a baud
// rate, the replay player's format; Bytes is it as an .ANS file.
package ending

import (
	"strconv"
	"strings"
)

// Baud is the default pacing: a fast modem of the day.
const Baud = 9600

// frameMS is how much line time a chunk covers, so a player writes about
// one a frame.
const frameMS = 16

// opKind is what an op is.
type opKind int

const (
	opBytes opKind = iota
	opPause
	opWait
	opMark
)

type op struct {
	kind opKind
	b    []byte
	ms   int // pause or wait
	name string
}

// Stream is a byte builder that remembers the colour it last set, so it
// only sends a change, as a good ANSI editor's save did.
type Stream struct {
	ops    []op
	buf    []byte
	fg, bg int
}

func newStream() *Stream { return &Stream{fg: -1, bg: -1} }

func (s *Stream) flush() {
	if len(s.buf) > 0 {
		s.ops = append(s.ops, op{kind: opBytes, b: s.buf})
	}
	s.buf = nil
}

// raw sends text as CP437; a character CP437 lacks is sent as '?'.
func (s *Stream) raw(text string) *Stream {
	for _, r := range text {
		switch {
		case r < 0x80:
			s.buf = append(s.buf, byte(r))
		default:
			if b, ok := enc[r]; ok {
				s.buf = append(s.buf, b)
			} else {
				s.buf = append(s.buf, '?')
			}
		}
	}
	return s
}

func (s *Stream) pause(ms int) *Stream {
	s.flush()
	s.ops = append(s.ops, op{kind: opPause, ms: ms})
	return s
}

// v2a maps a VGA colour number to an ANSI colour index.
var v2a = [8]int{0, 4, 2, 6, 1, 5, 3, 7}

// color sets VGA colours (0-15 fg, 0-7 bg), the way ANSI.SYS takes them.
func (s *Stream) color(fg, bg int) *Stream {
	if fg == s.fg && bg == s.bg {
		return s
	}
	parts := []string{"0"}
	if fg >= 8 {
		parts = append(parts, "1")
	}
	if fg&7 != 7 {
		parts = append(parts, strconv.Itoa(30+v2a[fg&7]))
	}
	if bg != 0 {
		parts = append(parts, strconv.Itoa(40+v2a[bg&7]))
	}
	s.raw("\x1b[" + strings.Join(parts, ";") + "m")
	s.fg, s.bg = fg, bg
	return s
}

func (s *Stream) at(row, col int) *Stream {
	return s.raw("\x1b[" + strconv.Itoa(row) + ";" + strconv.Itoa(col) + "H")
}

func (s *Stream) cls() *Stream {
	s.fg, s.bg = -1, -1
	return s.raw("\x1b[0m\x1b[2J")
}

// put writes text at row, col in one colour.
func (s *Stream) put(row, col int, text string, fg int) *Stream {
	return s.at(row, col).color(fg, 0).raw(text)
}

// add writes text where the cursor is, in fg.
func (s *Stream) add(text string, fg int) *Stream {
	return s.color(fg, 0).raw(text)
}

// typ writes text a character at a time with a pause each, a sysop
// typing (or a door pretending to).
func (s *Stream) typ(row, col int, text string, fg, ms int) *Stream {
	s.at(row, col).color(fg, 0)
	for _, r := range text {
		s.raw(string(r))
		if r != ' ' {
			s.pause(ms)
		}
	}
	return s
}

// center is the column that centres text of length n in 80.
func center(n int) int {
	return max(1, floorDiv(80-n, 2)+1)
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// cell is one screen cell; a nil *cell in a row keeps what is there.
type cell struct {
	ch     rune
	fg, bg int
}

// cells writes a row of cells, sending a cursor move only over a gap.
func (s *Stream) cells(row, col int, list []*cell) *Stream {
	cur := -1
	for i, c := range list {
		if c == nil {
			continue
		}
		x := col + i
		if x < 1 || x > 80 || (row == 25 && x == 80) {
			continue // never the corner: it scrolls
		}
		if cur != x {
			s.at(row, x)
		}
		s.color(c.fg, c.bg).raw(string(c.ch))
		cur = x + 1
	}
	return s
}

// prompt shows a pause prompt on row 25 and waits there for a key (or,
// auto-advancing for a movie, 1.5s). Unless last, it is wiped once the
// key comes, as a door's "more" prompt was.
func (s *Stream) prompt(text string, fg int, last bool) *Stream {
	s.at(25, center(runeLen(text))).color(fg, 0).raw(text).color(7, 0)
	s.flush()
	s.ops = append(s.ops, op{kind: opWait, ms: 1500})
	if !last {
		s.at(25, 1).raw("\x1b[2K")
	}
	return s
}

// mark names this point (the final screen, where Skip goes).
func (s *Stream) mark(name string) *Stream {
	s.flush()
	s.ops = append(s.ops, op{kind: opMark, name: name})
	return s
}

func (s *Stream) end() *Stream {
	s.flush()
	return s
}

// Chunk is bytes to write at T ms into the movie; a Wait chunk holds
// for a key there (a player waiting stops its clock).
type Chunk struct {
	T    int    `json:"t"`
	D    []byte `json:"d"`
	Wait bool   `json:"w,omitempty"`
}

// Movie is a paced stream: its chunks, its length in ms, and the chunk
// index of each mark.
type Movie struct {
	Chunks   []Chunk        `json:"chunks"`
	Duration int            `json:"duration"`
	Marks    map[string]int `json:"marks,omitempty"`
}

// Pace times the stream at a baud rate: 10 bits a byte (8-N-1), a chunk
// cut each 16ms of line time. Baud 0 is instant (every pause kept).
func (s *Stream) Pace(baud int) Movie {
	s.flush()
	per := 0.0
	if baud > 0 {
		per = 10000 / float64(baud)
	}
	type chunk struct {
		t    float64
		b    []byte
		wait bool
	}
	var out []*chunk
	var cur *chunk
	t := 0.0
	marks := map[string]int{}
	for _, o := range s.ops {
		switch o.kind {
		case opPause:
			t += float64(o.ms)
			cur = nil
		case opWait:
			// A wait is a chunk of its own; its hold counts in the timeline.
			out = append(out, &chunk{t: t, wait: true})
			t += float64(o.ms)
			cur = nil
		case opMark:
			marks[o.name] = len(out)
			cur = nil
		default:
			for _, b := range o.b {
				if cur == nil || t-cur.t >= frameMS {
					cur = &chunk{t: t}
					out = append(out, cur)
				}
				cur.b = append(cur.b, b)
				t += per
			}
		}
	}
	m := Movie{Chunks: make([]Chunk, len(out)), Duration: int(jsRound(t))}
	for i, c := range out {
		d := c.b
		if d == nil {
			d = []byte{}
		}
		m.Chunks[i] = Chunk{T: int(jsRound(c.t)), D: d, Wait: c.wait}
	}
	if len(marks) > 0 {
		m.Marks = marks
	}
	return m
}

// Bytes is the whole stream, pauses dropped: what a .ANS file holds.
func (s *Stream) Bytes() []byte {
	s.flush()
	var all []byte
	for _, o := range s.ops {
		if o.kind == opBytes {
			all = append(all, o.b...)
		}
	}
	return all
}

// rng is a seeded PRNG (mulberry32, as the prototype's): the same
// sequence every time, so a movie's art is stable.
func rng(seed uint32) func() float64 {
	a := seed
	return func() float64 {
		a += 0x6d2b79f5
		t := a
		t = (t ^ t>>15) * (t | 1)
		t ^= t + (t^t>>7)*(t|61)
		return float64(t^t>>14) / 4294967296
	}
}

// pick is floor(r() * n), the prototype's way to draw an index.
func pick(r func() float64, n int) int { return int(r() * float64(n)) }
