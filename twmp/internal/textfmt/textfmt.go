// Package textfmt formats numbers for twmp's pages and messages, so they
// read the same everywhere.
package textfmt

import "strconv"

// Comma writes n with thousands separators: 9,999 and -1,250.
func Comma[T ~int | ~int64](n T) string {
	s := strconv.FormatInt(int64(n), 10)
	neg := ""
	if n < 0 {
		neg, s = "-", s[1:]
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return neg + s
}
