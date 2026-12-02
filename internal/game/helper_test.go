package game

import "testing"

// Every helper's archive is embedded with the listed checksum, and the
// games it lists exist.
func TestHelpersRegistered(t *testing.T) {
	for _, h := range AllHelpers() {
		for _, a := range h.Archives {
			if _, err := archiveData(a); err != nil {
				t.Errorf("%s: %v", h.ID, err)
			}
		}
		for _, g := range h.Games {
			if _, err := Lookup(g); err != nil {
				t.Errorf("%s lists unknown game %s", h.ID, g)
			}
		}
		if got, err := LookupHelper(h.ID); err != nil || got.Name != h.Name {
			t.Errorf("LookupHelper(%s) = %v, %v", h.ID, got.Name, err)
		}
	}
}
