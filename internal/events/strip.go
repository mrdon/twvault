package events

import "strings"

// Strip removes ANSI escape sequences and carriage returns from s and
// applies backspaces, leaving the text a player would read. Cursor
// positioning is lost; Turn.Screen has the rendered screen.
func Strip(s string) string {
	var b strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case r == 0x1B:
			if i+1 < len(rs) && rs[i+1] == '[' {
				// CSI: parameters, then a final byte in @..~
				i += 2
				for i < len(rs) && (rs[i] < '@' || rs[i] > '~') {
					i++
				}
			} else {
				i++ // two-byte escape
			}
		case r == '\r', r == 0x07, r == 0:
		case r == '\b':
			out := []rune(b.String())
			if len(out) > 0 && out[len(out)-1] != '\n' {
				b.Reset()
				b.WriteString(string(out[:len(out)-1]))
			}
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
