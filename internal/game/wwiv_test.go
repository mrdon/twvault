package game

import (
	"bytes"
	"testing"
)

func TestWWIVWriter(t *testing.T) {
	var b bytes.Buffer
	w := newWWIVWriter(&b)
	// A colour code split across writes, a form feed and plain text.
	w.Write([]byte("\fA\x03"))
	w.Write([]byte("1B\x036C\x034"))
	want := "\x1b[2J\x1b[HA\x1b[0;1;36;40mB\x1b[0;1;5;31;40mC\x1b[0;1;37;44m"
	if got := b.String(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
