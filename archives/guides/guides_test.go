package guides

import (
	"io/fs"
	"strings"
	"testing"
)

// TestChecksums reads every guide file, so a changed byte, a missing
// file or a member gone from a bundled archive fails here.
func TestChecksums(t *testing.T) {
	ids := map[string]bool{}
	for _, g := range All {
		if g.ID == "" || g.Title == "" || g.Authors == "" || g.Date == "" || len(g.Sources) == 0 || len(g.Files) == 0 {
			t.Errorf("%q: needs an ID, title, authors, date, sources and files", g.ID)
		}
		if ids[g.ID] {
			t.Errorf("duplicate guide %q", g.ID)
		}
		ids[g.ID] = true
		for _, f := range g.Files {
			data, err := f.Read()
			if err != nil {
				t.Error(err)
				continue
			}
			if _, err := g.Text(data); err != nil {
				t.Errorf("%s: %v", f.Name, err)
			}
		}
	}
}

// TestAllListed keeps FS and the catalogue in step: a copied file no
// guide lists would be embedded but never shown.
func TestAllListed(t *testing.T) {
	listed := map[string]bool{}
	for _, g := range All {
		for _, f := range g.Files {
			listed[f.Name] = true
		}
	}
	fs.WalkDir(FS, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && !listed[p] {
			t.Errorf("%s is not in any guide", p)
		}
		return err
	})
}

// TestText checks the decoding: CP437 box drawing in Iago's banner,
// the Write document's text run, and no DOS end-of-file mark.
func TestText(t *testing.T) {
	for _, tc := range []struct{ id, file, want string }{
		{"iago", "iagowm11/IAGO", "╓──╥──┐"},
		{"tw-bible", "twbible1/TWBIBLE.WRI", "Captured October 21,1993 - updated (103d only!) March 1994"},
		{"martech", "tw2002/2002103D.ZIP!103DNOTE.TXT", "Text by Dan Roseen"},
	} {
		g := byID(t, tc.id)
		for _, f := range g.Files {
			if f.Name != tc.file {
				continue
			}
			data, err := f.Read()
			if err != nil {
				t.Fatal(err)
			}
			s, err := g.Text(data)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(s, tc.want) {
				t.Errorf("%s: text lacks %q", tc.file, tc.want)
			}
			if strings.ContainsAny(s, "\r\x1a") || strings.Contains(s, "→") {
				t.Errorf("%s: control characters left in the text", tc.file)
			}
		}
	}
}

func byID(t *testing.T, id string) Guide {
	for _, g := range All {
		if g.ID == id {
			return g
		}
	}
	t.Fatalf("no guide %q", id)
	return Guide{}
}
