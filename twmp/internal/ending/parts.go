package ending

import (
	"math"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/twmp/internal/textfmt"
)

// Gradients for the big font, a pixel row each (7 rows), top lit.
var (
	gold   = []paint{solid(15), solid(14), solid(14), solid(14), solid(6), solid(6), tex('▓', 6)}
	blood  = []paint{solid(15), solid(12), solid(12), solid(12), solid(4), solid(4), tex('▓', 4)}
	shadow = tex('░', 8)
)

// seg is a run of text in one colour.
type seg struct {
	text string
	fg   int
}

// segs writes a line of runs, centred unless col; typed a character at
// a time if ms.
func segs(s *Stream, row int, parts []seg, ms, col int) {
	n := 0
	for _, p := range parts {
		n += runeLen(p.text)
	}
	x := col
	if x == 0 {
		x = center(n)
	}
	for _, p := range parts {
		if ms > 0 {
			s.typ(row, x, p.text, p.fg, ms)
		} else {
			s.put(row, x, p.text, p.fg)
		}
		x += runeLen(p.text)
	}
}

// fit shortens parts[k] (a name, a game) until the line is at most width
// wide, then, if still too wide, cuts runs from the end. The art was
// laid out for short names; a long one must not run off the screen.
func fit(parts []seg, width, k int) []seg {
	out := append([]seg(nil), parts...)
	n := 0
	for _, p := range out {
		n += runeLen(p.text)
	}
	if n <= width {
		return out
	}
	over := n - width
	if k >= 0 && k < len(out) {
		cut := min(over, runeLen(out[k].text))
		out[k].text = clip(out[k].text, runeLen(out[k].text)-cut)
		over -= cut
	}
	for i := len(out) - 1; over > 0 && i >= 0; i-- {
		cut := min(over, runeLen(out[i].text))
		out[i].text = clip(out[i].text, runeLen(out[i].text)-cut)
		over -= cut
	}
	return out
}

// bar is a progress bar of w cells, pct full: solid over shaded, filling
// in steps.
func bar(s *Stream, row, col, w, pct, fg, empty, steps int) {
	full := int(jsRound(float64(w*pct) / 100))
	s.put(row, col, strings.Repeat("░", w), empty)
	for i := 1; i <= steps; i++ {
		n := int(jsRound(float64(full*i) / float64(steps)))
		s.put(row, col, strings.Repeat("█", n), fg)
		if steps > 1 {
			s.pause(70)
		}
	}
}

// jsRound is JavaScript's Math.round: halves go up.
func jsRound(x float64) float64 {
	r := math.Floor(x)
	if x-r >= 0.5 {
		r++
	}
	return r
}

func runeLen(s string) int { return len([]rune(s)) }

// clip cuts s to at most n characters, and the spaces a cut leaves.
func clip(s string, n int) string {
	r := []rune(s)
	if n < 0 {
		n = 0
	}
	if len(r) <= n {
		return s
	}
	return strings.TrimRight(string(r[:n]), " ")
}

func padEnd(s string, n int) string {
	return s + strings.Repeat(" ", max(0, n-runeLen(s)))
}

func padStart(s string, n int) string {
	return strings.Repeat(" ", max(0, n-runeLen(s))) + s
}

func up(s string) string { return strings.ToUpper(s) }

// capFirst capitalises a sentence's first letter.
func capFirst(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

func comma(n int64) string { return textfmt.Comma(n) }

func itoa(n int) string { return strconv.Itoa(n) }

func ordinal(n int) string {
	suf := "th"
	if n%100 < 11 || n%100 > 13 {
		switch n % 10 {
		case 1:
			suf = "st"
		case 2:
			suf = "nd"
		case 3:
			suf = "rd"
		}
	}
	return itoa(n) + suf
}

// holding words a hold of n days: " and holds it a day", " and holds
// it 3 days"; nothing for none (a census).
func holding(it string, n int) string {
	switch {
	case n <= 0:
		return ""
	case n == 1:
		return " and holds " + it + " a day"
	}
	return " and holds " + it + " " + itoa(n) + " days"
}
