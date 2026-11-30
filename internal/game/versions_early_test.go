package game

import "testing"

func TestEarlyArchivesEmbedded(t *testing.T) {
	for _, v := range earlyVersions {
		for _, a := range v.Archives {
			if _, err := archiveData(a); err != nil {
				t.Errorf("%s: %v", v.ID, err)
			}
		}
		if _, err := Lookup(v.ID); err != nil {
			t.Errorf("%s not registered: %v", v.ID, err)
		}
	}
}

func TestMatchAny(t *testing.T) {
	pats := []string{"TW2001.*", "extern.*"}
	for name, want := range map[string]bool{"TW2001.COM": true, "TW2001.003": true, "EXTERN.COM": true, "TWEDIT.COM": false} {
		if got := matchAny(pats, name); got != want {
			t.Errorf("matchAny(%q) = %v, want %v", name, got, want)
		}
	}
}
