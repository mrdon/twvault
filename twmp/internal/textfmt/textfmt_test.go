package textfmt

import "testing"

func TestComma(t *testing.T) {
	for _, c := range []struct {
		n    int64
		want string
	}{{0, "0"}, {999, "999"}, {1000, "1,000"}, {-100, "-100"}, {-1250, "-1,250"},
		{1234567, "1,234,567"}, {-1234567, "-1,234,567"}} {
		if got := Comma(c.n); got != c.want {
			t.Errorf("Comma(%d) = %q, want %q", c.n, got, c.want)
		}
	}
}
