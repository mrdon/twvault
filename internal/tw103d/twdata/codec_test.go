package twdata

import "testing"

func TestReal48(t *testing.T) {
	for _, c := range []struct {
		b    []byte
		want float64
	}{
		{[]byte{0x89, 0, 0, 0, 0, 0x16}, 300}, // 1.03d starting credits
		{[]byte{0x88, 0, 0, 0, 0, 0x1f}, 159},
		{[]byte{0x81, 0, 0, 0, 0, 0}, 1},
		{[]byte{0x81, 0, 0, 0, 0, 0x80}, -1},
		{[]byte{0, 1, 2, 3, 4, 5}, 0},
	} {
		if got := Real48(c.b); got != c.want {
			t.Errorf("Real48(% x) = %v, want %v", c.b, got, c.want)
		}
	}
}

func TestPString(t *testing.T) {
	if got := PString([]byte("\x05Probeip\x00")); got != "Probe" {
		t.Errorf("PString = %q", got)
	}
	if got := PString([]byte("\x09ab")); got != "ab" {
		t.Errorf("PString past the end = %q", got)
	}
}
