package gameart

import (
	"bytes"
	"encoding/xml"
	"testing"
)

func TestSVGIsStableAndDiffers(t *testing.T) {
	a := SVG("db144c6a-3290-4b9b-a04e-a088f02158e6")
	if !bytes.Equal(a, SVG("db144c6a-3290-4b9b-a04e-a088f02158e6")) {
		t.Fatal("same ID drew two different pictures")
	}
	if bytes.Equal(a, SVG("f8c8bf63-a710-4cd7-8667-5977e37f61c7")) {
		t.Fatal("two IDs drew the same picture")
	}
	d := xml.NewDecoder(bytes.NewReader(a))
	for {
		if _, err := d.Token(); err != nil {
			if err.Error() != "EOF" {
				t.Fatalf("not well-formed XML: %v", err)
			}
			break
		}
	}
}
