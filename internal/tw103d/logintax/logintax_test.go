package logintax

import (
	"bytes"
	"testing"
)

// 10% encodes as the program's own constant, 0.1 rounded up.
func TestTaxConstants(t *testing.T) {
	if got := extended(Stock); !bytes.Equal(got, taxRateStock) {
		t.Errorf("10%%: % x, want % x", got, taxRateStock)
	}
	if got := extended(50); !bytes.Equal(got, hexb("0000000000000080 fe3f")) {
		t.Errorf("50%%: % x", got)
	}
	if !bytes.Equal(extended(0), make([]byte, 10)) {
		t.Error("0% is not a zero")
	}
}
